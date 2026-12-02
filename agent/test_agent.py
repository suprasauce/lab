import asyncio
import os
import threading
import time
import unittest
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

from fastapi.testclient import TestClient

from main import create_app
import json
from schemas import Clarification, GeneratedStrategy


class FakeGraph:
    def __init__(self, hold=False, fail=False):
        self.gate = threading.Event()
        if not hold:
            self.gate.set()
        self.calls = []
        self.fail = fail

    async def ainvoke(self, state):
        self.calls.append(state)
        while not self.gate.is_set():
            await asyncio.sleep(0.01)
        if self.fail:
            raise RuntimeError("private provider error")
        if len(state["messages"]) == 1:
            return {"type": "clarification", "message": "What entry time?", "script": ""}
        return {"type": "ready", "message": "Sell at 09:15 Open.", "script": "def initialize(ctx):\n    ctx.configure()\ndef on_candle(ctx):\n    pass\n"}


def prompt(cid="chat1", mid="user1", text="Short call"):
    return {"id": cid, "message": {"id": mid, "role": "user", "parts": [{"type": "text", "text": text}]}}


def events(response):
    return [json.loads(line[6:]) for line in response.text.splitlines()
            if line.startswith("data: ") and line != "data: [DONE]"]


class AgentTests(unittest.TestCase):
    headers = {"X-User-ID": "2"}

    def test_sse_clarification_script_history_and_followup(self):
        graph = FakeGraph()
        with TestClient(create_app(graph)) as client:
            response = client.post("/api/chat", headers=self.headers, json=prompt())
            self.assertEqual(response.status_code, 200)
            self.assertEqual(response.headers["x-vercel-ai-ui-message-stream"], "v1")
            self.assertTrue(response.headers["content-type"].startswith("text/event-stream"))
            chunks = events(response)
            self.assertEqual(chunks[0]["type"], "start")
            self.assertEqual([e["type"] for e in chunks], ["start", "data-waiting-status", "text-start", "text-delta", "text-end", "message-metadata", "finish"])
            self.assertTrue(response.text.endswith("data: [DONE]\n\n"))
            self.assertEqual(chunks[3]["delta"], "What entry time?")
            response = client.post("/api/chat", headers=self.headers, json=prompt(mid="user2", text="09:15"))
            part = next(e for e in events(response) if e["type"] == "data-script")
            self.assertIn("def initialize", part["data"]["source"])
            self.assertNotIn("html", part["data"])
            history = client.get("/api/messages?chatId=chat1", headers=self.headers).json()
            self.assertEqual(history["messages"][-1]["parts"][1], part)
            self.assertEqual(len(history["messages"]), 4)
            self.assertEqual(len(graph.calls[1]["messages"]), 3)
            self.assertEqual(client.get("/api/history", headers=self.headers).json()["chats"][0]["title"], "Short call")
            self.assertEqual(client.post("/api/chat", headers=self.headers, json=prompt(mid="user2")).status_code, 409)
            self.assertEqual(client.get("/api/chat/chat1/stream", headers=self.headers).status_code, 204)

    def test_ownership_history_and_restart(self):
        with TestClient(create_app(FakeGraph())) as client:
            client.post("/api/chat", headers=self.headers, json=prompt())
            other = {"X-User-ID": "3"}
            self.assertEqual(client.get("/api/history", headers=other).json(), {"chats": [], "hasMore": False})
            self.assertEqual(client.get("/api/messages?chatId=chat1", headers=other).status_code, 404)
            self.assertEqual(client.post("/api/chat", headers=other, json=prompt(mid="x")).status_code, 404)
            self.assertEqual(client.get("/api/chat/chat1/stream", headers=other).status_code, 404)
            client.post("/api/chat", headers=self.headers, json=prompt(cid="chat2", mid="x"))
            page = client.get("/api/history?limit=1", headers=self.headers).json()
            self.assertTrue(page["hasMore"])
            self.assertEqual(page["chats"][0]["id"], "chat2")
            self.assertEqual(client.get("/api/history?starting_after=chat2", headers=self.headers).json()["chats"][0]["id"], "chat1")
        with TestClient(create_app(FakeGraph())) as client:
            self.assertEqual(client.get("/api/messages?chatId=chat1", headers=self.headers).status_code, 404)

    def test_inflight_overlap_and_resume(self):
        graph = FakeGraph(hold=True)
        with TestClient(create_app(graph)) as client:
            result = {}
            worker = threading.Thread(target=lambda: result.update(response=client.post("/api/chat", headers=self.headers, json=prompt())))
            worker.start()
            try:
                for _ in range(100):
                    if graph.calls: break
                    time.sleep(0.01)
                self.assertTrue(graph.calls)
                self.assertEqual(client.post("/api/chat", headers=self.headers, json=prompt(mid="overlap")).status_code, 409)
                pending = client.get("/api/messages?chatId=chat1", headers=self.headers).json()["messages"][-1]
                self.assertEqual(pending["metadata"]["status"], "PENDING")
                graph.gate.set()
            finally:
                graph.gate.set(); worker.join(timeout=5)
            self.assertFalse(worker.is_alive())
            self.assertEqual(result["response"].status_code, 200)

    def test_failure_stream_is_stored_and_allows_retry(self):
        graph = FakeGraph(fail=True)
        with TestClient(create_app(graph)) as client:
            response = client.post("/api/chat", headers=self.headers, json=prompt())
            self.assertTrue(any(e["type"] == "error" for e in events(response)))
            self.assertNotIn("private provider", response.text)
            self.assertEqual(len(graph.calls), 1)
            graph.fail = False
            self.assertEqual(client.post("/api/chat", headers=self.headers, json=prompt(mid="next")).status_code, 200)
            self.assertEqual(len(graph.calls[1]["messages"]), 2)

    def test_validation_removed_routes_and_auth(self):
        with TestClient(create_app(FakeGraph())) as client:
            body = prompt(text=" ")
            self.assertEqual(client.post("/api/chat", headers=self.headers, json=body).status_code, 400)
            body = prompt(); body["message"]["role"] = "assistant"
            self.assertEqual(client.post("/api/chat", headers=self.headers, json=body).status_code, 400)
            self.assertEqual(client.post("/api/chat", json=prompt()).status_code, 401)
            self.assertEqual(client.get("/api/conversations", headers=self.headers).status_code, 404)
            self.assertEqual(client.post("/api/jobs", headers=self.headers, json={}).status_code, 404)

    def test_backtest_api_reads_scope_and_errors(self):
        with TestClient(create_app(FakeGraph())) as client:
            with patch("database.list_backtests", return_value=[]) as listing:
                self.assertEqual(client.get("/api/backtests", headers=self.headers).json(), {"backtests": []})
                listing.assert_called_once_with(2)
            value = {"id": "7", "status": "COMPLETED", "script": "saved source", "summary": {}, "positions": [], "trades": []}
            with patch("database.get_backtest", return_value=value) as detail:
                self.assertEqual(client.get("/api/backtests/7", headers=self.headers).json(), value)
                detail.assert_called_once_with(7, 2)
            with patch("database.get_backtest", return_value=None):
                self.assertEqual(client.get("/api/backtests/7", headers=self.headers).status_code, 404)
            with patch("database.get_backtest", side_effect=RuntimeError("secret DSN")):
                response = client.get("/api/backtests/7", headers=self.headers)
                self.assertEqual(response.status_code, 500)
                self.assertNotIn("secret", response.text)


class DatabaseTests(unittest.TestCase):
    def test_read_queries_and_status_mapping(self):
        import database
        with patch("database.connect") as connect:
            connection = connect.return_value.__enter__.return_value
            connection.execute.return_value.fetchall.return_value = [(9, "PENDING", "2026-01-01T00:00:00Z")]
            self.assertEqual(database.list_backtests(2)[0]["id"], "9")
            sql, params = connection.execute.call_args.args
            self.assertIn("WHERE user_id = %s", sql)
            self.assertIn("ORDER BY created_at DESC", sql)
            self.assertEqual(params, (2,))
            for status, results, extra in (
                ("PENDING", None, {}),
                ("COMPLETED", {"summary": {}, "positions": [], "trades": []}, {"summary": {}, "positions": [], "trades": []}),
                ("FAILED", {"error": "Missing data"}, {"error": "Missing data"}),
            ):
                connection.execute.return_value.fetchone.return_value = (7, status, results, "original script")
                self.assertEqual(database.get_backtest(7, 2), {"id": "7", "status": status, "script": "original script", **extra})
                sql, params = connection.execute.call_args.args
                self.assertIn("WHERE id = %s AND user_id = %s", sql)
                self.assertEqual(params, (7, 2))
            connection.execute.return_value.fetchone.return_value = None
            self.assertIsNone(database.get_backtest(7, 3))


class ServiceTests(unittest.IsolatedAsyncioTestCase):
    async def test_services_share_state_without_http_requests(self):
        from errors import ServiceError
        from schemas import ChatRequest
        from service.chat import submit
        from service.get_messages import get_messages
        from service.list_history import list_history
        from service.resume_chat import resume
        from state import AgentState

        state = AgentState(graph=FakeGraph(hold=True))
        reply, task = submit(state, ChatRequest.model_validate(prompt()), 2)
        try:
            self.assertIs(resume(state, "chat1", 2)[0], reply)
            self.assertEqual(get_messages(state, "chat1", 2)["messages"][-1]["metadata"]["status"], "PENDING")
            self.assertEqual(list_history(state, 2)["chats"][0]["id"], "chat1")
            self.assertEqual(list_history(state, 3)["chats"], [])
            with self.assertRaises(ServiceError) as failure:
                get_messages(state, "chat1", 3)
            self.assertEqual(failure.exception.status_code, 404)
            with self.assertRaises(ServiceError) as failure:
                submit(state, ChatRequest.model_validate(prompt(mid="overlap")), 2)
            self.assertEqual(failure.exception.status_code, 409)
            state.graph.gate.set()
            await task
            self.assertEqual(reply["metadata"]["status"], "COMPLETED")
            self.assertIsNone(resume(state, "chat1", 2))
            self.assertEqual(state.tasks, set())
            self.assertEqual(AgentState().conversations, {})
        finally:
            task.cancel()
            await asyncio.gather(task, return_exceptions=True)


class ValidationTests(unittest.TestCase):
    def test_application_starts_with_moved_workflow_without_model_requests(self):
        with patch.dict(os.environ, {"OPENAI_API_KEY": "test-only"}):
            with TestClient(create_app()) as client:
                self.assertEqual(client.get("/api/history", headers={"X-User-ID": "2"}).json(),
                                 {"chats": [], "hasMore": False})
                self.assertIsNotNone(client.app.state.agent.graph)

    def test_all_controllers_use_shared_user_validation(self):
        with TestClient(create_app(FakeGraph())) as client:
            endpoints = [
                ("GET", "/api/history"), ("GET", "/api/messages?chatId=x"),
                ("POST", "/api/chat"), ("GET", "/api/chat/x/stream"),
                ("GET", "/api/backtests"), ("GET", "/api/backtests/1"),
            ]
            for method, path in endpoints:
                for value in (None, "0", "invalid", "9223372036854775808"):
                    headers = {} if value is None else {"X-User-ID": value}
                    kwargs = {"json": prompt()} if method == "POST" else {}
                    response = client.request(method, path, headers=headers, **kwargs)
                    self.assertEqual(response.status_code, 401, (path, value, response.text))
                    self.assertEqual(response.json(), {"error": "A valid X-User-ID header is required."})


class GraphTests(unittest.IsolatedAsyncioTestCase):
    async def test_real_graph_routes_questions_then_generation(self):
        from workflow.graph import create_graph
        client = SimpleNamespace(responses=SimpleNamespace(parse=AsyncMock(side_effect=[
            SimpleNamespace(output_parsed=Clarification(needs_clarification=True, message="Dates?", requirements="")),
            SimpleNamespace(output_parsed=Clarification(needs_clarification=False, message="", requirements="NIFTY, Jan 2026")),
            SimpleNamespace(output_parsed=GeneratedStrategy(summary="Agreed rules", script="source")),
        ])))
        with patch("workflow.graph.AsyncOpenAI", return_value=client):
            graph, _ = create_graph()
        state = {"messages": [{"id": "1", "role": "user", "parts": [{"type": "text", "text": "Short call"}]} ]}
        state["messages"].append({"id": "2", "role": "assistant", "parts": [{"type": "data-script", "data": {"language": "python", "source": "previous source"}}]})
        result = await graph.ainvoke(state)
        self.assertEqual(result["type"], "clarification")
        self.assertEqual(client.responses.parse.await_count, 1)
        result = await graph.ainvoke(state)
        self.assertEqual(result["type"], "ready")
        self.assertEqual(result["script"], "source")
        self.assertEqual(client.responses.parse.await_count, 3)
        call = client.responses.parse.call_args_list[0].kwargs
        self.assertFalse(call["store"])
        self.assertIn("The script controls the candle", call["input"][0]["content"])
        self.assertEqual(call["input"][1], {"role": "user", "content": "Short call"})
        self.assertEqual(client.responses.parse.call_args_list[-1].kwargs["input"][2],
                         {"role": "assistant", "content": "previous source"})


if __name__ == "__main__":
    unittest.main()

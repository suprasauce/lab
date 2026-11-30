import asyncio
import os
import threading
import time
import unittest
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

from fastapi.testclient import TestClient

from main import create_app, text_content, script_content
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


class AgentTests(unittest.TestCase):
    def request(self, client):
        return client.post("/jobs", json={"messages": [
            {"id": 1, "role": "user", "content": text_content("Short call")}
        ]})

    def finish(self, client, job_id):
        for _ in range(200):
            response = client.get(f"/jobs/{job_id}")
            self.assertEqual(response.status_code, 200)
            if response.json()["status"] != "PENDING":
                return response.json()
            time.sleep(0.01)
        self.fail("Job did not complete")

    def test_async_job_and_consumption(self):
        graph = FakeGraph(hold=True)
        with TestClient(create_app(graph)) as client:
            response = self.request(client)
            self.assertEqual(response.status_code, 202)
            jid = response.json()["id"]
            pending = client.get(f"/jobs/{jid}").json()
            self.assertEqual(pending["status"], "PENDING")
            self.assertNotIn("messages", pending)
            self.assertEqual(client.get(f"/jobs/{jid}").status_code, 200)
            graph.gate.set()
            result = self.finish(client, jid)
            self.assertEqual(result["content"], text_content("What entry time?"))
            self.assertEqual(client.get(f"/jobs/{jid}").status_code, 404)
            self.assertEqual(len(graph.calls), 1)

    def test_generated_script_is_returned_with_button(self):
        with TestClient(create_app(FakeGraph())) as client:
            messages = [
                {"id": 1, "role": "user", "content": text_content("Short call")},
                {"id": 2, "role": "assistant", "status": "COMPLETED", "content": text_content("When?")},
                {"id": 3, "role": "user", "content": text_content("09:15")},
            ]
            jid = client.post("/jobs", json={"messages": messages}).json()["id"]
            reply = self.finish(client, jid)
            self.assertEqual([b["type"] for b in reply["content"]], ["text", "html"])
            self.assertIn('data-action="run-backtest"', reply["content"][1]["data"]["html"])
            self.assertIn("def initialize", reply["content"][1]["data"]["script"])

    def test_failed_job_is_consumed_and_not_retried(self):
        graph = FakeGraph(fail=True)
        with TestClient(create_app(graph)) as client:
            jid = self.request(client).json()["id"]
            result = self.finish(client, jid)
            self.assertEqual(result["status"], "FAILED")
            self.assertNotIn("private", str(result))
            self.assertEqual(client.get(f"/jobs/{jid}").status_code, 404)
            self.assertEqual(len(graph.calls), 1)

    def test_validation_removed_routes_and_restart(self):
        with TestClient(create_app(FakeGraph())) as client:
            for body in ({}, {"messages": []}, {"messages": "bad"}):
                self.assertEqual(client.post("/jobs", json=body).status_code, 422)
            self.assertEqual(client.get("/conversations").status_code, 404)
            self.assertEqual(client.post("/turns", json={}).status_code, 404)
            jid = self.request(client).json()["id"]
        with TestClient(create_app(FakeGraph())) as client:
            self.assertEqual(client.get(f"/jobs/{jid}").status_code, 404)

    def test_html_escapes_source(self):
        block = script_content('<script>alert(1)</script>')
        self.assertNotIn('<script>', block['data']['html'])
        self.assertEqual(block['data']['script'], '<script>alert(1)</script>')

    def test_service_starts_without_paid_request(self):
        with patch.dict(os.environ, {"OPENAI_API_KEY": "test-only"}):
            with TestClient(create_app()) as client:
                self.assertEqual(set(client.get('/openapi.json').json()['paths']), {'/jobs', '/jobs/{job_id}'})


class GraphTests(unittest.IsolatedAsyncioTestCase):
    async def test_real_graph_routes_questions_then_generation(self):
        from graph import create_graph
        client = SimpleNamespace(responses=SimpleNamespace(parse=AsyncMock(side_effect=[
            SimpleNamespace(output_parsed=Clarification(needs_clarification=True, message="Dates?", requirements="")),
            SimpleNamespace(output_parsed=Clarification(needs_clarification=False, message="", requirements="NIFTY, Jan 2026")),
            SimpleNamespace(output_parsed=GeneratedStrategy(summary="Agreed rules", script="source")),
        ])))
        with patch("graph.AsyncOpenAI", return_value=client):
            graph, _ = create_graph()
        state = {"messages": [{"id": 1, "role": "user", "content": text_content("Short call")} ]}
        state["messages"].append({"id": 2, "role": "assistant", "content": [script_content("previous source")]})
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

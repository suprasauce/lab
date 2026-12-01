"""Conversation server and backtest reads; Go handles submission and execution."""
import asyncio
import logging
import json
from datetime import datetime, timezone
from contextlib import asynccontextmanager
from uuid import uuid4

from fastapi import Depends, FastAPI, Header, HTTPException, Query
from fastapi.responses import JSONResponse, StreamingResponse, Response
from fastapi.exceptions import RequestValidationError

import database

from schemas import ChatRequest

logger = logging.getLogger(__name__)


def event(data):
    return "data: " + json.dumps(data, ensure_ascii=False) + "\n\n"


def create_app(graph=None):
    conversations = {}
    tasks = set()

    async def generate(conversation, reply):
        try:
            result = await app.state.graph.ainvoke({
                "messages": [m for m in conversation["messages"]
                             if m.get("metadata", {}).get("status") not in ("PENDING", "FAILED")],
            })
            parts = [{"type": "text", "text": result["message"], "state": "done"}]
            if result["type"] == "ready":
                if not result["script"].strip():
                    raise ValueError("Generated script is empty")
                parts.append({"type": "data-script", "id": reply["id"] + "-script",
                              "data": {"language": "python", "source": result["script"]}})
            reply.update(parts=parts, metadata={"status": "COMPLETED"})
        except Exception as error:
            logger.error("Agent generation failed (%s)", type(error).__name__)
            reply.update(parts=[{"type": "text", "text": "Strategy generation failed. Please try again.", "state": "done"}],
                         metadata={"status": "FAILED"})

    @asynccontextmanager
    async def lifespan(app):
        client = None
        if graph is None:
            from graph import create_graph
            app.state.graph, client = create_graph()
        else:
            app.state.graph = graph
        try:
            yield
        finally:
            for task in list(tasks):
                task.cancel()
            await asyncio.gather(*tasks, return_exceptions=True)
            if client is not None:
                await client.close()

    app = FastAPI(lifespan=lifespan, docs_url=None, redoc_url=None)

    @app.exception_handler(HTTPException)
    async def http_error(request, error):
        return JSONResponse(status_code=error.status_code, content={"error": error.detail})

    @app.exception_handler(RequestValidationError)
    async def validation_error(request, error):
        return JSONResponse(status_code=400, content={"error": "Invalid request."})

    def user_id(x_user_id: str | None = Header(default=None)):
        try:
            value = int(x_user_id or "")
            if not 0 < value <= 9223372036854775807:
                raise ValueError()
            return value
        except ValueError:
            raise HTTPException(401, "A valid X-User-ID header is required.")

    def owned(cid, uid):
        conversation = conversations.get(cid)
        if conversation is None or conversation["user_id"] != uid:
            raise HTTPException(404, "Conversation not found.")
        return conversation

    @app.get("/api/history")
    async def history(limit: int = Query(default=20, ge=1, le=100),
                      starting_after: str | None = None, ending_before: str | None = None,
                      uid: int = Depends(user_id)):
        if starting_after and ending_before:
            raise HTTPException(400, "Provide only one history cursor.")
        chats = sorted((c for c in conversations.values() if c["user_id"] == uid),
                       key=lambda c: c["createdAt"], reverse=True)
        cursor = starting_after or ending_before
        if cursor:
            index = next((i for i, c in enumerate(chats) if c["id"] == cursor), None)
            if index is None:
                raise HTTPException(404, "Conversation not found.")
            chats = chats[index + 1:] if starting_after else chats[:index]
        return {"chats": [{k: c[k] for k in ("id", "title", "createdAt", "visibility")}
                          for c in chats[:limit]], "hasMore": len(chats) > limit}

    @app.get("/api/messages")
    async def messages(chatId: str, uid: int = Depends(user_id)):
        conversation = owned(chatId, uid)
        return {"messages": conversation["messages"], "visibility": "private", "isReadonly": False}

    @app.post("/api/chat")
    async def chat(body: ChatRequest, uid: int = Depends(user_id)):
        conversation = conversations.get(body.id)
        if conversation is not None:
            owned(body.id, uid)
            if conversation["messages"][-1].get("metadata", {}).get("status") == "PENDING":
                raise HTTPException(409, "This conversation already has a pending response.")
            if any(m["id"] == body.message.id for m in conversation["messages"]):
                raise HTTPException(409, "Message was already submitted.")
        if len(tasks) >= 64:
            raise HTTPException(503, "Agent is busy; try again later.")
        if conversation is None:
            title = " ".join(p.text for p in body.message.parts).strip()[:80]
            conversation = {"id": body.id, "user_id": uid, "title": title,
                            "createdAt": datetime.now(timezone.utc).isoformat(),
                            "visibility": "private", "messages": []}
            conversations[body.id] = conversation
        conversation["messages"].append(body.message.model_dump())
        reply = {"id": uuid4().hex, "role": "assistant", "parts": [], "metadata": {"status": "PENDING"}}
        conversation["messages"].append(reply)
        task = asyncio.create_task(generate(conversation, reply))
        tasks.add(task)
        task.add_done_callback(tasks.discard)

        conversation["task"] = task
        return stream_response(reply, task)

    @app.get("/api/chat/{chat_id}/stream")
    async def resume_chat(chat_id: str, uid: int = Depends(user_id)):
        conversation = owned(chat_id, uid)
        task = conversation.get("task")
        if task is None or task.done():
            return Response(status_code=204)
        return stream_response(conversation["messages"][-1], task)

    def stream_response(reply, task):
        async def stream():
            yield event({"type": "start", "messageId": reply["id"]})
            yield event({"type": "data-waiting-status", "data": {"message": "Thinking..."}, "transient": True})
            while not task.done():
                done, _ = await asyncio.wait({task}, timeout=15)
                if not done:
                    yield ": keep-alive\n\n"
            text_id = reply["id"] + "-text"
            yield event({"type": "text-start", "id": text_id})
            yield event({"type": "text-delta", "id": text_id, "delta": reply["parts"][0]["text"]})
            yield event({"type": "text-end", "id": text_id})
            for part in reply["parts"][1:]:
                yield event(part)
            yield event({"type": "message-metadata", "messageMetadata": reply["metadata"]})
            if reply["metadata"]["status"] == "FAILED":
                yield event({"type": "error", "errorText": reply["parts"][0]["text"]})
            yield event({"type": "finish", "finishReason": "error" if reply["metadata"]["status"] == "FAILED" else "stop"})
            yield "data: [DONE]\n\n"

        return StreamingResponse(stream(), media_type="text/event-stream", headers={
            "x-vercel-ai-ui-message-stream": "v1", "Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no",
        })

    @app.get("/api/backtests")
    def list_backtests(uid: int = Depends(user_id)):
        try:
            return {"backtests": database.list_backtests(uid)}
        except Exception as error:
            logger.error("List backtests failed (%s)", type(error).__name__)
            raise HTTPException(500, "Failed to retrieve backtests.")

    @app.get("/api/backtests/{id}")
    def get_backtest(id: str, uid: int = Depends(user_id)):
        try:
            backtest_id = int(id)
            if not 0 < backtest_id <= 9223372036854775807:
                raise ValueError()
        except ValueError:
            raise HTTPException(404, "Backtest not found.")
        try:
            result = database.get_backtest(backtest_id, uid)
        except Exception as error:
            logger.error("Get backtest failed (%s)", type(error).__name__)
            raise HTTPException(500, "Failed to retrieve backtest.")
        if result is None:
            raise HTTPException(404, "Backtest not found.")
        return result

    return app


app = create_app()

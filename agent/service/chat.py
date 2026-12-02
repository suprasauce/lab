import asyncio
import logging
from datetime import datetime, timezone
from uuid import uuid4

from errors import ServiceError
from service.conversations import owned

logger = logging.getLogger(__name__)


async def generate(state, conversation, reply):
    try:
        result = await state.graph.ainvoke({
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


def submit(state, body, user_id):
    conversation = state.conversations.get(body.id)
    if conversation is not None:
        owned(state, body.id, user_id)
        if conversation["messages"][-1].get("metadata", {}).get("status") == "PENDING":
            raise ServiceError(409, "This conversation already has a pending response.")
        if any(m["id"] == body.message.id for m in conversation["messages"]):
            raise ServiceError(409, "Message was already submitted.")
    if len(state.tasks) >= 64:
        raise ServiceError(503, "Agent is busy; try again later.")
    if conversation is None:
        title = " ".join(p.text for p in body.message.parts).strip()[:80]
        conversation = {"id": body.id, "user_id": user_id, "title": title,
                        "createdAt": datetime.now(timezone.utc).isoformat(),
                        "visibility": "private", "messages": []}
        state.conversations[body.id] = conversation
    conversation["messages"].append(body.message.model_dump())
    reply = {"id": uuid4().hex, "role": "assistant", "parts": [], "metadata": {"status": "PENDING"}}
    conversation["messages"].append(reply)
    task = asyncio.create_task(generate(state, conversation, reply))
    state.tasks.add(task)
    task.add_done_callback(state.tasks.discard)
    conversation["task"] = task
    return reply, task

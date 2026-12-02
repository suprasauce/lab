"""AI SDK SSE formatting shared by chat and resume endpoints."""
import asyncio
import json
from fastapi.responses import StreamingResponse


def event(data):
    return "data: " + json.dumps(data, ensure_ascii=False) + "\n\n"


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


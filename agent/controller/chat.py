from fastapi import Depends
from schemas import ChatRequest
from service import chat as service
from state import AgentState, get_state
from validation import user_id
from controller.stream import stream_response


async def chat(body: ChatRequest, uid: int = Depends(user_id), state: AgentState = Depends(get_state)):
    reply, task = service.submit(state, body, uid)
    return stream_response(reply, task)

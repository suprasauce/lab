from fastapi import Depends
from fastapi.responses import Response
from service import resume_chat as service
from state import AgentState, get_state
from validation import user_id
from controller.stream import stream_response


async def resume_chat(chat_id: str, uid: int = Depends(user_id), state: AgentState = Depends(get_state)):
    result = service.resume(state, chat_id, uid)
    if result is None:
        return Response(status_code=204)
    return stream_response(*result)

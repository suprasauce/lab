from fastapi import Depends
from service import get_messages as service
from state import AgentState, get_state
from validation import user_id


async def messages(chatId: str, uid: int = Depends(user_id), state: AgentState = Depends(get_state)):
    return service.get_messages(state, chatId, uid)

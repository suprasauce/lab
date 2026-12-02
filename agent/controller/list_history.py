from fastapi import Depends, Query
from service import list_history as service
from state import AgentState, get_state
from validation import user_id


async def history(limit: int = Query(default=20, ge=1, le=100),
                  starting_after: str | None = None, ending_before: str | None = None,
                  uid: int = Depends(user_id), state: AgentState = Depends(get_state)):
    return service.list_history(state, uid, limit, starting_after, ending_before)

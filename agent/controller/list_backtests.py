from fastapi import Depends
from service import list_backtests as service
from validation import user_id


def list_backtests(uid: int = Depends(user_id)):
    return service.list_backtests(uid)

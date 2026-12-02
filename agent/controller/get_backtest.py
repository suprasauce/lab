from fastapi import Depends
from service import get_backtest as service
from validation import positive_int, user_id


def get_backtest(id: str, uid: int = Depends(user_id)):
    backtest_id = positive_int(id, 404, "Backtest not found.")
    return service.get_backtest(backtest_id, uid)

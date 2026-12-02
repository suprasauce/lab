import logging
import database
from errors import ServiceError

logger = logging.getLogger(__name__)


def get_backtest(backtest_id, user_id):
    try:
        result = database.get_backtest(backtest_id, user_id)
    except Exception as error:
        logger.error("Get backtest failed (%s)", type(error).__name__)
        raise ServiceError(500, "Failed to retrieve backtest.")
    if result is None:
        raise ServiceError(404, "Backtest not found.")
    return result

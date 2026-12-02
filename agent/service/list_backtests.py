import logging
import database
from errors import ServiceError

logger = logging.getLogger(__name__)


def list_backtests(user_id):
    try:
        return {"backtests": database.list_backtests(user_id)}
    except Exception as error:
        logger.error("List backtests failed (%s)", type(error).__name__)
        raise ServiceError(500, "Failed to retrieve backtests.")

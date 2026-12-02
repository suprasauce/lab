"""Shared controller validation and consistent HTTP error responses."""
from fastapi import Header, HTTPException
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from errors import ServiceError


def positive_int(value, status_code, message):
    try:
        number = int(value or "")
        if not 0 < number <= 9223372036854775807:
            raise ValueError()
        return number
    except (TypeError, ValueError):
        raise ServiceError(status_code, message)


def user_id(x_user_id: str | None = Header(default=None)):
    return positive_int(x_user_id, 401, "A valid X-User-ID header is required.")


async def service_error(request, error):
    return JSONResponse(status_code=error.status_code, content={"error": error.message})


async def http_error(request, error):
    return JSONResponse(status_code=error.status_code, content={"error": error.detail})


async def invalid_request(request, error):
    return JSONResponse(status_code=400, content={"error": "Invalid request."})


def register_error_handlers(app):
    app.add_exception_handler(ServiceError, service_error)
    app.add_exception_handler(HTTPException, http_error)
    app.add_exception_handler(RequestValidationError, invalid_request)

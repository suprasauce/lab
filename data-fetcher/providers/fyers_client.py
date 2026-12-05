"""FYERS authentication and synchronous requests; no automatic token renewal."""

import hashlib
import os
import secrets
from urllib.parse import urlencode

import requests

BASE_URL = "https://api-t1.fyers.in"
AUTH_ERROR_CODES = {-8, -15, -16, -17}


class FyersAuthError(RuntimeError):
    pass


def required_env(name):
    value = os.environ.get(name, "").strip()
    if not value:
        raise RuntimeError(f"{name} is required for FYERS")
    return value


def login_url(app_id, redirect_uri, state):
    return BASE_URL + "/api/v3/generate-authcode?" + urlencode({
        "client_id": app_id, "redirect_uri": redirect_uri,
        "response_type": "code", "state": state,
    })


def authentication_required(app_id, redirect_uri):
    return FyersAuthError(
        "FYERS authorization is required. Open this login URL:\n"
        + login_url(app_id, redirect_uri, secrets.token_urlsafe(32))
        + "\nAfter login, copy the auth_code from the redirected URL into "
        "FYERS_AUTH_CODE in .env (or the OS environment), then restart the server. "
        "The fetcher exchanges it for an access token held only in memory. "
        "Auth codes expire and are single-use; use a fresh code after a successful exchange."
    )


def response_payload(response):
    try:
        payload = response.json()
    except ValueError:
        raise RuntimeError(f"FYERS returned invalid JSON (HTTP {response.status_code})") from None
    if not isinstance(payload, dict):
        raise RuntimeError("FYERS returned an invalid response")
    return payload


def exchange_auth_code(app_id, secret_id, code):
    try:
        response = requests.post(BASE_URL + "/api/v3/validate-authcode", json={
            "grant_type": "authorization_code",
            "appIdHash": hashlib.sha256(f"{app_id}:{secret_id}".encode()).hexdigest(),
            "code": code,
        }, timeout=30, allow_redirects=False)
    except requests.RequestException:
        raise RuntimeError("FYERS token exchange network request failed; check connectivity") from None
    try:
        payload = response_payload(response)
        if not 200 <= response.status_code < 300 or payload.get("s") != "ok":
            message = f"FYERS token exchange failed (HTTP {response.status_code}, code {payload.get('code')}); check app credentials and repeat login"
            if response.status_code in (400, 401, 403) or (200 <= response.status_code < 300 and payload.get("code") not in (-360, -429)):
                raise FyersAuthError(message)
            raise RuntimeError(message)
        token = payload.get("access_token")
        if not isinstance(token, str) or not token:
            raise RuntimeError("FYERS token exchange did not return an access token")
        return token
    finally:
        response.close()


class FyersClient:
    def __init__(self):
        self.app_id = required_env("FYERS_APP_ID")
        self.redirect_uri = required_env("FYERS_REDIRECT_URI")
        code = os.environ.get("FYERS_AUTH_CODE", "").strip()
        if not code:
            raise authentication_required(self.app_id, self.redirect_uri)
        secret_id = required_env("FYERS_SECRET_ID")
        try:
            self.token = exchange_auth_code(self.app_id, secret_id, code)
        except FyersAuthError as error:
            raise FyersAuthError(str(error) + "\n" + str(authentication_required(self.app_id, self.redirect_uri))) from None
        self.session = requests.Session()
        self.session.headers.update({"Authorization": f"{self.app_id}:{self.token}", "Accept": "application/json"})

    def validate_access_token(self):
        # Profile is read-only; do not print or retain account details.
        self._get("/api/v3/profile")

    def _get(self, path, params=None):
        try:
            response = self.session.get(BASE_URL + path, params=params, timeout=30, allow_redirects=False)
        except requests.RequestException:
            raise RuntimeError("FYERS network request failed; check connectivity") from None
        try:
            # Some authentication failures arrive as HTTP 200 with a negative code.
            if response.status_code == 401:
                raise authentication_required(self.app_id, self.redirect_uri)
            payload = response_payload(response)
            if payload.get("code") in AUTH_ERROR_CODES:
                raise authentication_required(self.app_id, self.redirect_uri)
            if not 200 <= response.status_code < 300 or payload.get("s") != "ok":
                raise RuntimeError(f"FYERS API request failed (HTTP {response.status_code}, code {payload.get('code')})")
            return payload
        finally:
            response.close()

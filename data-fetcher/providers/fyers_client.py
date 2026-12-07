"""FYERS authentication and synchronous requests; no automatic token renewal."""

import hashlib
import csv
import io
import os
import secrets
import time
import re
from decimal import Decimal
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
        self.last_request = 0.0

    def validate_access_token(self):
        # Profile is read-only; do not print or retain account details.
        self._get("/api/v3/profile")

    def _get(self, path, params=None):
        # Sequential requests: conservatively stay below Prime data API limits.
        time.sleep(max(0, 1.0 - (time.monotonic() - self.last_request)))
        self.last_request = time.monotonic()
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
            if 200 <= response.status_code < 300 and payload.get("s") == "no_data" and payload.get("candles") == []:
                return payload
            if not 200 <= response.status_code < 300 or payload.get("s") != "ok":
                raise RuntimeError(f"FYERS API request failed (HTTP {response.status_code}, code {payload.get('code')})")
            return payload
        finally:
            response.close()

    def resolve_underlying(self, symbol):
        # Public download deliberately uses no authenticated session/headers.
        try:
            with requests.get("https://public.fyers.in/sym_details/NSE_CM.csv", timeout=30) as response:
                response.raise_for_status()
                matches = {row[9] for row in csv.reader(io.StringIO(response.text))
                           if len(row) > 13 and row[13].upper() == symbol.upper()
                           and row[9].endswith("-INDEX")}
        except requests.RequestException:
            raise RuntimeError("FYERS symbol master request failed") from None
        if len(matches) != 1:
            raise ValueError(f"Expected one exact NSE index match for {symbol!r}; found {len(matches)}")
        return matches.pop()

    def expired_option_contracts(self, instrument, expiry):
        payload = self._get("/data/history/fno/expired/underlying-symbols", {
            "symbol": instrument, "expiry_date": expiry.isoformat(),
        })
        try:
            data = payload["data"]
            symbols = data["contracts"]["options"]
            if data["expiry_date"] != expiry.isoformat() or not isinstance(symbols, list):
                raise ValueError()
            contracts = []
            for symbol in dict.fromkeys(symbols):
                # Parse only symbols returned by FYERS discovery. Both monthly
                # (YYMMM) and weekly (YY + month code + DD) formats are supported.
                match = re.fullmatch(re.escape("NSE:" + data["symbol"]) +
                    r"(?:\d{2}[A-Z]{3}|\d{2}[1-9OND]\d{2})(\d+(?:\.\d+)?)(CE|PE)", symbol)
                if not match:
                    raise ValueError()
                contracts.append((symbol, Decimal(match[1]), {"CE": "CALL", "PE": "PUT"}[match[2]]))
            return contracts
        except (KeyError, TypeError, ValueError):
            raise RuntimeError("FYERS returned invalid expired contract metadata") from None

    def historical(self, symbol, start, end, *, options=False):
        params = {"symbol": symbol, "resolution": "1", "date_format": "1",
                  "range_from": start.isoformat(), "range_to": end.isoformat()}
        if options:
            params.update(include_oi=0, include_greeks=1)
        return self._get("/data/history/fno/expired/historical-data" if options else "/data/history", params)

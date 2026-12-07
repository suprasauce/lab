"""Offline checks for manual FYERS authentication; no broker/database access."""

import hashlib
import os
import runpy
from pathlib import Path
import unittest
from urllib.parse import parse_qs, urlsplit
from unittest.mock import Mock, patch

import requests

from main import app, safe_message
from providers import create_provider
from providers import fyers_client as auth


class FyersTests(unittest.TestCase):
    def setUp(self):
        context = patch.dict(os.environ, {"FYERS_APP_ID": "test-100", "FYERS_SECRET_ID": "private-secret",
                                          "FYERS_REDIRECT_URI": "https://example.test/callback",
                                          "FYERS_AUTH_CODE": "auth-code"})
        context.start()
        self.addCleanup(context.stop)
        self.token_response = Mock(status_code=200)
        self.token_response.json.return_value = {"s": "ok", "access_token": "private-token"}
        context = patch.object(auth.requests, "post", return_value=self.token_response)
        self.post = context.start()
        self.addCleanup(context.stop)
        self.response = Mock(status_code=200)
        self.response.json.return_value = {"s": "ok", "code": 200, "data": {"name": "private profile"}}
        self.session = Mock()
        self.session.get.return_value = self.response
        self.session.headers = {}
        context = patch.object(auth.requests, "Session", return_value=self.session)
        context.start()
        self.addCleanup(context.stop)

    def test_code_is_exchanged_and_token_is_checked_at_provider_startup(self):
        provider = create_provider("fyers")
        self.session.get.assert_called_once_with(auth.BASE_URL + "/api/v3/profile", params=None, timeout=30, allow_redirects=False)
        self.assertEqual(self.session.headers["Authorization"], "test-100:private-token")
        self.response.close.assert_called_once()
        self.post.assert_called_once_with(auth.BASE_URL + "/api/v3/validate-authcode", json={
            "grant_type": "authorization_code", "code": "auth-code",
            "appIdHash": hashlib.sha256(b"test-100:private-secret").hexdigest(),
        }, timeout=30, allow_redirects=False)
        self.assertEqual(os.environ["FYERS_AUTH_CODE"], "auth-code")
        self.token_response.close.assert_called_once()

    def test_missing_code_prints_url_without_network_request(self):
        with patch.dict(os.environ, {"FYERS_AUTH_CODE": ""}):
            with self.assertRaises(auth.FyersAuthError) as error:
                create_provider("fyers")
        self.session.get.assert_not_called()
        message = str(error.exception)
        self.assertIn("FYERS_AUTH_CODE", message)
        self.post.assert_not_called()
        url = next(line for line in message.splitlines() if line.startswith("https://"))
        query = parse_qs(urlsplit(url).query)
        self.assertEqual(query["client_id"], ["test-100"])
        self.assertEqual(query["redirect_uri"], ["https://example.test/callback"])
        self.assertTrue(query["state"][0])
        self.assertNotIn("private-secret", message)

    def test_invalid_or_expired_token_requires_login(self):
        for status, code in ((401, None), (200, -8), (200, -15), (200, -16), (200, -17)):
            with self.subTest(status=status, code=code):
                self.response.status_code = status
                self.response.json.return_value = {"s": "error", "code": code}
                with self.assertRaises(auth.FyersAuthError):
                    create_provider("fyers")

    def test_network_and_rate_limit_errors_do_not_request_login(self):
        for failure in (requests.Timeout("private-token"), requests.ConnectionError("private-secret")):
            self.session.get.side_effect = failure
            with self.assertRaisesRegex(RuntimeError, "network request failed") as error:
                create_provider("fyers")
            self.assertNotIn("private", str(error.exception))
            self.session.get.side_effect = None
        for status, payload in ((429, {"s": "error", "code": -429}), (503, {"s": "error", "code": -99})):
            self.response.status_code = status
            self.response.json.return_value = payload
            with self.assertRaisesRegex(RuntimeError, "API request failed"):
                create_provider("fyers")
    
    def test_expiry_after_startup_uses_same_auth_instructions(self):
        client = create_provider("fyers").client
        self.response.json.return_value = {"s": "error", "code": -17}
        with self.assertRaisesRegex(auth.FyersAuthError, "generate-authcode"):
            client._get("/data/history")

    def test_successful_empty_history_is_not_an_error(self):
        client = create_provider("fyers").client
        self.response.json.return_value = {"s": "no_data", "candles": []}
        with patch.object(auth.time, "sleep"):
            self.assertEqual(client._get("/data/history")["candles"], [])
        self.response.status_code = 422
        with patch.object(auth.time, "sleep"), self.assertRaises(RuntimeError):
            client._get("/data/history")

    def test_rejected_or_used_code_prints_new_login_url(self):
        for status, code in ((400, -10), (200, -17)):
            with self.subTest(status=status):
                self.token_response.status_code = status
                self.token_response.json.return_value = {"s": "error", "code": code}
                with self.assertRaisesRegex(auth.FyersAuthError, "FYERS_AUTH_CODE") as error:
                    create_provider("fyers")
                self.assertIn("generate-authcode", str(error.exception))
                self.session.get.assert_not_called()

    def test_token_exchange_network_and_rate_errors_remain_distinct(self):
        self.post.side_effect = requests.Timeout("auth-code private-secret")
        with self.assertRaisesRegex(RuntimeError, "network request failed") as error:
            create_provider("fyers")
        self.assertNotIn("generate-authcode", str(error.exception))
        self.assertNotIn("private", str(error.exception))
        self.post.side_effect = None
        self.token_response.status_code = 429
        self.token_response.json.return_value = {"s": "error", "code": -429}
        with self.assertRaises(RuntimeError) as error:
            create_provider("fyers")
        self.assertNotIn("generate-authcode", str(error.exception))

    def test_exchange_failure_never_exposes_response_secrets(self):
        response = Mock(status_code=400)
        response.json.return_value = {"s": "error", "code": -1, "message": "private-secret auth-code"}
        with patch.object(auth.requests, "post", return_value=response):
            with self.assertRaises(RuntimeError) as error:
                auth.exchange_auth_code("test-100", "private-secret", "auth-code")
        self.assertNotIn("private-secret", str(error.exception))
        self.assertNotIn("auth-code", str(error.exception))
        response.close.assert_called_once()

    def test_fyers_secrets_are_redacted_from_http_errors(self):
        self.assertEqual(safe_message(RuntimeError("private-secret auth-code")), "[redacted] [redacted]")

    def test_startup_exits_cleanly_when_authentication_is_required(self):
        with patch.dict(os.environ, {"MARKET_DATA_PROVIDER": "fyers"}), \
                patch("providers.create_provider", side_effect=auth.FyersAuthError("Open login URL")), \
                self.assertRaises(SystemExit) as error:
            runpy.run_path(str(Path(__file__).resolve().parents[1] / "main.py"), run_name="__main__")
        self.assertEqual(str(error.exception), "Open login URL")

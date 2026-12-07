"""Offline FYERS ingestion tests using the shared transactional SQL double."""

from datetime import date, datetime
from unittest import TestCase
from unittest.mock import MagicMock, Mock, patch

import database
from candles import MARKET_ZONE
from main import app
from providers.fyers import FyersProvider
from providers.fyers_client import FyersClient
from test_service import Store


class FyersIngestionTests(TestCase):
    def setUp(self):
        self.store = Store()
        self.client = Mock()
        self.client.resolve_underlying.return_value = "NSE:NIFTY50-INDEX"
        self.client.expired_option_contracts.return_value = [
            ("NSE:NIFTY26JAN25000CE", 25000, "CALL"),
            ("NSE:NIFTY2612725000PE", 25000, "PUT"),
        ]
        self.price, self.iv = 100, 18.5
        self.client.historical.side_effect = self.history
        for context in (
            patch("providers.fyers.FyersClient", return_value=self.client),
            patch("database.connect", side_effect=self.store.connect),
        ):
            context.start()
            self.addCleanup(context.stop)
        self.provider = FyersProvider()
        context = patch.dict(app.config, {"DATA_PROVIDER": self.provider})
        context.start()
        self.addCleanup(context.stop)
        self.http = app.test_client()

    def history(self, symbol, start, end, *, options=False):
        self.assertEqual(self.store.connections, 0)
        self.assertFalse(self.store.in_transaction)
        timestamp = int(datetime.combine(start, datetime.min.time(), MARKET_ZONE).replace(hour=9, minute=15).timestamp())
        columns = ["timestamp", "open", "high", "low", "close", "volume"]
        row = [timestamp, self.price, self.price + 10, self.price - 10, self.price, -1]
        if options:
            columns += ["iv", "delta"]
            row += [self.iv, .2]
        return {"s": "ok", "columns": columns, "candles": [row, row]}

    def chain(self):
        return self.http.post("/option-chain/fetch", json={"underlying": "NIFTY", "expiry": "2026-01-27"})

    def test_chain_45_dte_atomic_insert_skip_and_refresh(self):
        result = self.chain()
        self.assertEqual(result.status_code, 200, result.json)
        self.assertEqual(len(self.store.options), 2)
        self.assertEqual(self.store.commits, 1)
        self.assertTrue(self.store.chain_fetched)
        for call in self.client.historical.call_args_list:
            self.assertEqual(call.args[1:], (date(2025, 12, 13), date(2026, 1, 27)))
        self.assertTrue(self.client.historical.call_args_list[-1].kwargs["options"])
        self.assertEqual(next(iter(self.store.options.values()))[-1], 18.5)
        self.assertEqual(next(iter(self.store.options.values()))[3], 10000)
        self.client.reset_mock()
        self.assertEqual(self.chain().json["status"], "already_exists")
        self.client.historical.assert_not_called()
        self.store.chain_fetched = False
        self.price, self.iv = 120, None
        self.assertEqual(self.chain().status_code, 200)
        self.assertEqual(len(self.store.contracts), 2)
        self.assertEqual(len(self.store.options), 2)
        row = next(iter(self.store.options.values()))
        self.assertEqual(row[3:8], (12000, 13000, 11000, 12000, -1))
        self.assertIsNone(row[-1])

    def test_fetch_failure_does_not_write(self):
        self.client.historical.side_effect = [self.history("NIFTY", date(2025,12,13), date(2026,1,27)), RuntimeError("failure")]
        self.assertEqual(self.chain().status_code, 502)
        self.assertFalse(self.store.contracts)
        self.assertEqual(self.store.commits, 0)

    def test_empty_discovery_fails_but_empty_contract_history_is_valid(self):
        self.client.expired_option_contracts.return_value = []
        self.assertEqual(self.chain().status_code, 502)
        self.assertFalse(self.store.chain_fetched)
        self.client.expired_option_contracts.return_value = [("NSE:NIFTY26JAN25000CE", 25000, "CALL")]
        self.client.historical.side_effect = lambda *args, **kwargs: {"s":"no_data", "candles":[]}
        self.assertEqual(self.chain().status_code, 200)
        self.assertEqual(len(self.store.contracts), 1)
        self.assertFalse(self.store.options)
        self.assertTrue(self.store.chain_fetched)

    def test_columns_are_mapped_by_name(self):
        start = date(2026,1,1)
        payload = self.history("x", start, start, options=True)
        payload["columns"] = list(reversed(payload["columns"]))
        payload["candles"] = [list(reversed(row)) for row in payload["candles"]]
        row = self.provider._fetch_candles(start, start, lambda *_: payload)[0]
        self.assertEqual(row[2:], (10000,11000,9000,10000,-1,18.5))

    def test_write_and_commit_failures_roll_back(self):
        for failure in ("fail_batch", "fail_flag", "fail_commit"):
            with self.subTest(failure=failure):
                setattr(self.store, failure, 2 if failure == "fail_batch" else True)
                self.assertEqual(self.chain().status_code, 500)
                self.assertFalse(self.store.options)
                self.assertFalse(self.store.contracts)
                self.assertFalse(self.store.chain_fetched)
                setattr(self.store, failure, False)
                self.store.writes = 0

    def test_underlying_100_day_windows_and_overlap(self):
        body = {"underlying": "NIFTY", "start_date": "2026-01-01", "end_date": "2026-04-11"}
        self.assertEqual(self.http.post("/underlyings/fetch", json=body).status_code, 200)
        self.assertEqual([c.args[1:] for c in self.client.historical.call_args_list], [
            (date(2026,1,1), date(2026,4,10)), (date(2026,4,11), date(2026,4,11))])
        self.price = 125
        self.assertEqual(self.http.post("/underlyings/fetch", json=body).status_code, 200)
        self.assertEqual(len(self.store.underlyings), 2)
        self.assertTrue(all(row[3] == 12500 for row in self.store.underlyings.values()))

    def test_empty_and_invalid_candles(self):
        start = date(2026,1,1)
        self.assertEqual(self.provider._fetch_candles(start, start, lambda *_: {"s":"no_data", "candles":[]}), [])
        for iv in (float("nan"), float("inf")):
            self.iv = iv
            with self.assertRaisesRegex(RuntimeError, "invalid candle"):
                self.provider._fetch_candles(start, start, lambda *args: self.history("x", *args, options=True))

    def test_database_upserts_replace_all_market_fields(self):
        connection = MagicMock()
        cursor = connection.cursor.return_value.__enter__.return_value
        for function, fields in ((database.upsert_option_candles, ["open", "high", "low", "close", "volume", "iv"]),
                                 (database.upsert_underlying_candles, ["open", "high", "low", "close", "volume"])):
            function(connection, [])
            sql = cursor.executemany.call_args.args[0]
            for field in fields:
                self.assertIn(f"{field} = EXCLUDED.{field}", sql)
            self.assertIn("updated_at = NOW()", sql)


class FyersMarketClientTests(TestCase):
    def setUp(self):
        self.client = FyersClient.__new__(FyersClient)
        self.client._get = Mock()

    def test_discovery_parses_only_returned_monthly_and_weekly_symbols(self):
        self.client._get.return_value = {"data": {"symbol":"NIFTY", "expiry_date":"2026-01-27", "contracts":{"options":[
            "NSE:NIFTY26JAN25000CE", "NSE:NIFTY2612725000PE"]}}}
        rows = self.client.expired_option_contracts("NSE:NIFTY50-INDEX", date(2026,1,27))
        self.assertEqual([(r[1],r[2]) for r in rows], [(25000,"CALL"),(25000,"PUT")])
        self.client._get.return_value["data"]["expiry_date"] = "2026-01-20"
        with self.assertRaises(RuntimeError):
            self.client.expired_option_contracts("NSE:NIFTY50-INDEX", date(2026,1,27))

    def test_history_endpoint_and_greeks_flags(self):
        for options in (False, True):
            self.client.historical("symbol", date(2026,1,1), date(2026,1,2), options=options)
            path, params = self.client._get.call_args.args
            self.assertEqual(path, "/data/history/fno/expired/historical-data" if options else "/data/history")
            self.assertEqual(params["resolution"], "1")
            if options:
                self.assertEqual(params["include_greeks"], 1)

    def test_symbol_master_resolution(self):
        response = Mock()
        response.text = "1,NIFTY50-INDEX,10,0,0.05,,session,date,,NSE:NIFTY50-INDEX,10,10,26000,NIFTY\n"
        response.__enter__ = Mock(return_value=response)
        response.__exit__ = Mock(return_value=False)
        with patch("providers.fyers_client.requests.get", return_value=response):
            self.assertEqual(self.client.resolve_underlying("NIFTY"), "NSE:NIFTY50-INDEX")
            with self.assertRaises(ValueError):
                self.client.resolve_underlying("unknown")

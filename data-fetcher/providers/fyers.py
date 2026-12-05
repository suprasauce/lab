"""FYERS provider foundation: validate authentication before serving requests."""

from .fyers_client import FyersClient


class FyersProvider:
    def __init__(self):
        self.client = FyersClient()
        self.client.validate_access_token()

    def fetch_underlying(self, underlying, start_date, end_date):
        # TODO: Integrate FYERS historical underlying candles.
        raise NotImplementedError("FYERS underlying ingestion is not implemented")

    def fetch_option_chain(self, underlying, expiry):
        # TODO: Integrate FYERS expired contract discovery and historical candles.
        raise NotImplementedError("FYERS option-chain ingestion is not implemented")

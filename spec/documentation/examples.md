# Strategy examples

Topic: `examples`. Both complete strategies use the current run(ctx) lifecycle.
All code below was compiled and executed against synthetic SQL-backed market
data; this validates API usage, not actual data coverage or profitability.

Read [lifecycle](lifecycle.md), [market_data](market_data.md), [trading](trading.md),
and [option_chain](option_chain.md) before adapting these examples.

## Complete example: one entry per monthly expiry

Rules: sell one lot each of the closest 20-delta CE and PE once per expiry, from
09:30 when `21 < DTE <= 45`; exit from 15:15 when `DTE <= 21`, at current Opens.
No adjustments or re-entry. Both entry candles must exist; exit legs retry
independently when their candles are missing.

Monthly expiry dates are selected from PostgreSQL for January through June 2026.
No manually supplied calendar or expiry-date guessing is needed.

```python
def run(ctx):
    expiries = ctx.get_expiries(
        underlying="NIFTY", start="2026-01-01", end="2026-06-30",
        expiry_type="MONTHLY",
    )
    for expiry in expiries:
        ctx.state.clear()
        ctx.state["expiry"] = expiry
        ctx.simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date, on_candle=trade)


def trade(ctx):
    expiry = ctx.state["expiry"]
    dte = expiry.get_dte(ctx.date)

    if dte <= 21:
        if ctx.time >= "15:15":
            for name in ["call", "put"]:
                symbol = ctx.state.get(name + "_symbol")
                if symbol == None:
                    continue
                positions = ctx.get_positions(symbol)
                if not positions or positions[0].quantity == 0:
                    continue
                candle = ctx.get_candle(symbol)
                if candle != None:
                    ctx.place_trade(symbol, -positions[0].quantity, candle.open)
        return

    if dte > 45 or ctx.time < "09:30" or ctx.state.get("entered", False):
        return

    call = ctx.option_chain("NIFTY", expiry.date, "CE", filter("delta", 0.20))
    put = ctx.option_chain("NIFTY", expiry.date, "PE", filter("delta", 0.20))
    if call == None or put == None:
        return
    call_candle = ctx.get_candle(call)
    put_candle = ctx.get_candle(put)
    if call_candle == None or put_candle == None:
        return

    ctx.place_trade(call, -1, call_candle.open)
    ctx.place_trade(put, -1, put_candle.open)
    ctx.state.update({"entered": True, "call_symbol": call, "put_symbol": put})
```

The dates above constrain expiries; simulation includes the preceding 45 days.
Entry at or below 21 DTE is deliberately excluded, even if no earlier data exists.
If exit candles never become available before simulation ends, exposure remains
open. There is no guaranteed or automatic liquidation.

## Complete example: intraday one-lot ATM short call

Rules: one entry per day from 09:30, nearest weekly expiry including monthly weeks,
exit from 15:15. Both executions use current Open. Each day has fresh execution
state; weekends/holidays with no session data are skipped by the engine.

The 181 daily ranges are January 1 through June 30, 2026, inclusive. Session
detection uses underlying ID 1 as described in [lifecycle](lifecycle.md).

```python
def run(ctx):
    for i in range(181):
        day = date.add("2026-01-01", i)
        ctx.state.clear()
        ctx.simulate(start_date=day, end_date=day, on_candle=trade)


def trade(ctx):
    if ctx.time >= "15:15":
        symbol = ctx.state.get("symbol")
        if symbol != None:
            positions = ctx.get_positions(symbol)
            candle = ctx.get_candle(symbol)
            if positions and positions[0].quantity != 0 and candle != None:
                ctx.place_trade(symbol, -positions[0].quantity, candle.open)
        return

    if ctx.time < "09:30" or "symbol" in ctx.state:
        return
    expiry = ctx.get_expiry("NIFTY", "WEEKLY", 0)
    if expiry == None:
        return
    symbol = ctx.option_chain("NIFTY", expiry.date, "CE", filter("offset", 0))
    if symbol == None:
        return
    candle = ctx.get_candle(symbol)
    if candle == None:
        return
    ctx.place_trade(symbol, -1, candle.open)
    ctx.state["symbol"] = symbol
```

Scheduled exits run before entry logic, so entry is not attempted after exit time.
A missing exit candle is retried each minute through the final callback at 15:29.
Daily simulations isolate results; they do not create an exit if every retry fails.

[Documentation index](overview.md)

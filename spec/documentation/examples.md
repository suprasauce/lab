# Strategy examples

Each code block is a separate Starlark script. For a first backtest, try
the [single-symbol example](scripting.md). The strategies below require stored
NIFTY option chains. Check data coverage before choosing dates.

| Strategy | Selection rule | Simulation range |
|---|---|---|
| Monthly short strangle | Closest absolute delta to 0.20 for each leg | One window per monthly expiry |
| Intraday short call | Zero strike offset | One simulation per calendar date |
| EMA credit spreads | Two strike offsets in the next calendar week | One continuous simulation |

Use [get_lot_size](apis/trading.md) to convert lots to signed units. The examples
exit using `-position.quantity` because positions already report units. Each
[option_chain](apis/option_chain.md) call accepts the underlying, expiry date
string, option type and filter. Check the symbol and its [candle](apis/chart.md)
before submitting an order.

## One entry per monthly expiry

Rules: sell one lot each of the closest 20-delta CE and PE once per expiry, from
09:30 when `21 < DTE <= 45`; exit from 15:15 when `DTE <= 21`, at current Opens.
No adjustments or re-entry. Both entry candles must exist; exit legs retry
independently when their candles are missing.

Monthly expiry dates are selected from PostgreSQL for January through June 2026.
No manually supplied calendar or expiry-date guessing is needed.

```python
def run(ctx):
    expiries = get_expiries(
        underlying="NIFTY", start="2026-01-01", end="2026-06-30",
        expiry_type="MONTHLY",
    )
    for expiry in expiries:
        ctx.state.clear()
        ctx.state["expiry"] = expiry
        simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date, on_candle=trade)


def trade(ctx):
    expiry = ctx.state["expiry"]
    dte = expiry.get_dte(ctx.tick_date)

    if dte <= 21:
        if ctx.tick_time >= "15:15":
            for name in ["call", "put"]:
                symbol = ctx.state.get(name + "_symbol")
                if symbol == None:
                    continue
                positions = get_positions(symbol)
                if not positions or positions[0].quantity == 0:
                    continue
                candle = chart.get_candle(symbol)
                if candle != None:
                    place_trade(symbol, -positions[0].quantity, candle.open)
        return

    if dte > 45 or ctx.tick_time < "09:30" or ctx.state.get("entered", False):
        return

    selection = filter("delta", 0.20)
    call = option_chain("NIFTY", expiry.date, "CE", selection)
    put = option_chain("NIFTY", expiry.date, "PE", selection)
    if call == None or put == None:
        return
    call_candle = chart.get_candle(call)
    put_candle = chart.get_candle(put)
    if call_candle == None or put_candle == None:
        return

    place_trade(call, -get_lot_size(call), call_candle.open)
    place_trade(put, -get_lot_size(put), put_candle.open)
    ctx.state.update({"entered": True, "call_symbol": call, "put_symbol": put})
```

The dates above constrain expiries; simulation includes the preceding 45 days.
Entry at or below 21 DTE is deliberately excluded, even if no earlier data exists.
If exit candles never become available before simulation ends, exposure remains
open. There is no guaranteed or automatic liquidation.

## Intraday one-lot ATM short call

Rules: one entry per day from 09:30, nearest weekly expiry including monthly weeks,
exit from 15:15. Both executions use current Open. Each day has fresh execution
state; weekends/holidays with no session data are skipped by the engine.

The 181 daily ranges are January 1 through June 30, 2026, inclusive. Session
detection uses underlying ID 1 as described in [simulation](apis/simulation.md).

```python
def run(ctx):
    for i in range(181):
        day = date.add("2026-01-01", i)
        ctx.state.clear()
        simulate(start_date=day, end_date=day, on_candle=trade)


def trade(ctx):
    if ctx.tick_time >= "15:15":
        symbol = ctx.state.get("symbol")
        if symbol != None:
            positions = get_positions(symbol)
            candle = chart.get_candle(symbol)
            if positions and positions[0].quantity != 0 and candle != None:
                place_trade(symbol, -positions[0].quantity, candle.open)
        return

    if ctx.tick_time < "09:30" or "symbol" in ctx.state:
        return
    expiry = get_expiry("NIFTY", "WEEKLY", 0)
    if expiry == None:
        return
    symbol = option_chain("NIFTY", expiry.date, "CE", filter("offset", 0))
    if symbol == None:
        return
    candle = chart.get_candle(symbol)
    if candle == None:
        return
    place_trade(symbol, -get_lot_size(symbol), candle.open)
    ctx.state["symbol"] = symbol
```

Scheduled exits run before entry logic, so entry is not attempted after exit time.
A missing exit candle is retried each minute through the final callback at 15:29.
Daily simulations isolate results; they do not create an exit if every retry fails.

## Next-week EMA trend credit spreads

Adapted from backtest 456 for the current API and signed unit quantities.
One continuous simulation runs from 2019-01-01 through 2026-12-08; state and EMA
history persist across trading days.

Rules:

- Evaluate signals at 15-minute boundaries only when the script observed all 15
  preceding one-minute NIFTY candles. Compare the preceding completed Close with
  EMA 200, using EMA 20/50 for trend direction, all on `15m`.
- Bullish (`EMA20 > EMA50` and Close > EMA200): sell a PE two strikes below ATM
  and buy a PE six strikes below ATM. Bearish: sell a CE two strikes above ATM
  and buy a CE six strikes above ATM. One lot per leg; buy the hedge first.
- Choose a stored expiry in the **next Monday-Sunday calendar week**, including
  monthly expiries. This is not always `get_expiry(..., offset=1)`. The Monday
  anchor 2018-01-01 lets the helper derive weekdays with calendar-day differences.
- Enter at current option Opens once both candles exist. Hold overnight. Exit
  on an opposite EMA20/50 relationship or from 15:15 on expiry day; retry missing
  exit candles independently. Once flat, another qualifying signal can re-enter,
  including within the same callback. No stop loss is implemented.
- On expiry day at 15:29 only, if an exit option candle is absent but NIFTY's
  current candle exists, explicitly trade at intrinsic value calculated using
  its Close. This is a **synthetic strategy-chosen price**, not an observed option
  fill or the official settlement price. Otherwise, a missing exit remains open.

Important boundaries: 09:15 is a boundary, so the script can evaluate the preceding
session's complete final bar then. EMA uses completed bars; execution uses the
current minute's option Opens. Stored chain availability is still required:
an expiry with `option_chain_fetched=false` raises an error.
The helper examines at most three upcoming expiry rows. See
the MCP tool `get_available_instruments()` before choosing dates.

```python
def run(ctx):
    ctx.state.clear()
    simulate("2019-01-01", "2026-12-08", on_candle=trade)

def trade(ctx):
    s = ctx.state
    minute = int(ctx.tick_time[3:5])
    boundary = minute % 15 == 0
    complete = boundary and s.get("count", 0) == 15
    close = s.get("close")
    if boundary:
        s["count"] = 0
    spot = chart.get_candle("NIFTY")
    if spot != None:
        s["count"] = s.get("count", 0) + 1
        s["close"] = spot.close

    direction = 0
    fast = None
    slow = None
    if complete:
        fast = chart.ema("NIFTY", 20, "15m")
        slow = chart.ema("NIFTY", 50, "15m")
        long = chart.ema("NIFTY", 200, "15m")
        if fast != None and slow != None and long != None:
            if fast > slow and close > long:
                direction = 1
            elif fast < slow and close < long:
                direction = -1

    if s.get("legs"):
        if ctx.tick_date >= s["expiry"] and ctx.tick_time >= "15:15":
            s["exiting"] = True
        if complete and fast != None and slow != None:
            if (s["side"] == 1 and fast < slow) or (s["side"] == -1 and fast > slow):
                s["exiting"] = True
        if s.get("exiting", False):
            remaining = []
            for symbol in s["legs"]:
                p = get_positions(symbol)[0]
                c = chart.get_candle(symbol)
                if p.quantity != 0:
                    if c != None:
                        place_trade(symbol, -p.quantity, c.open)
                    elif ctx.tick_date == s["expiry"] and ctx.tick_time == "15:29" and spot != None:
                        parts = symbol.split("-")
                        strike = int(parts[2])
                        price = max(0, spot.close - strike) if parts[3] == "CE" else max(0, strike - spot.close)
                        place_trade(symbol, -p.quantity, price)
                    else:
                        remaining.append(symbol)
            s["legs"] = remaining
            if remaining:
                return
            s["exiting"] = False
        else:
            return

    if direction == 0 or spot == None:
        return
    expiry = get_next_week_expiry(ctx)
    if expiry == None:
        return
    typ = "PE" if direction == 1 else "CE"
    short = option_chain("NIFTY", expiry.date, typ, filter("offset", -2 * direction))
    hedge = option_chain("NIFTY", expiry.date, typ, filter("offset", -6 * direction))
    if short == None or hedge == None:
        return
    a = chart.get_candle(short)
    b = chart.get_candle(hedge)
    if a == None or b == None:
        return
    place_trade(hedge, get_lot_size(hedge), b.open)
    place_trade(short, -get_lot_size(short), a.open)
    s.update({"legs": [short, hedge], "expiry": expiry.date, "side": direction, "exiting": False})

def get_next_week_expiry(ctx):
    nearest = get_expiry("NIFTY", "WEEKLY", 0)
    if nearest == None:
        return None
    elapsed = nearest.get_dte("2018-01-01") - nearest.get_dte(ctx.tick_date)
    weekday = elapsed % 7
    next_monday = date.add(ctx.tick_date, 7 - weekday)
    next_sunday = date.add(next_monday, 6)
    for offset in range(3):
        expiry = get_expiry("NIFTY", "WEEKLY", offset)
        if expiry == None:
            return None
        if next_monday <= expiry.date and expiry.date <= next_sunday:
            return expiry
        if expiry.date > next_sunday:
            return None
    return None
```

[Documentation index](overview.md)

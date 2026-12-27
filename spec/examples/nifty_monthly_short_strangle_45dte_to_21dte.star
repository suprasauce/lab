# Monthly NIFTY short strangle. Starting at 45 calendar days to expiry,
# sell one call and one put on the first eligible tick from 09:30 IST.
# Starting at 21 DTE, buy each leg back from 15:15 IST.
# These dates select monthly expiries, not trading sessions.
FIRST_EXPIRY = "2026-01-01"
LAST_EXPIRY = "2026-06-30"
ENTRY_DTE = 45
EXIT_DTE = 21


def run(ctx):
    # Select the contract month before entry. A nearer expiry may still exist.
    expiries = get_expiries("NIFTY", FIRST_EXPIRY, LAST_EXPIRY, expiry_type="MONTHLY")
    for expiry in expiries:
        ctx.state.clear()
        ctx.state["expiry"] = expiry
        simulate(
            start_date=date.add(expiry.date, -ENTRY_DTE),
            end_date=expiry.date,
            on_candle=trade,
        )


def trade(ctx):
    expiry = ctx.state["expiry"]
    dte = expiry.get_dte(ctx.tick_date)

    # Keep trying on later sessions if a threshold falls on a non-trading day.
    if dte <= EXIT_DTE:
        if ctx.tick_time >= "15:15" and "legs" in ctx.state:
            close_strangle(ctx)
        return

    # Enter at most once per expiry, and never during the exit window.
    if dte <= ENTRY_DTE and ctx.tick_time >= "09:30" and "legs" not in ctx.state:
        open_strangle(ctx, expiry)


def current_bar(ctx, symbol):
    # Equal bounds request exactly this tick. A gap returns an empty list.
    now = ctx.tick_date + " " + ctx.tick_time
    bars = chart.get_candles(symbol, now, now, "1m")
    return bars[0] if bars else None


def open_strangle(ctx, expiry):
    # Target absolute delta 0.20 on both sides of the same expiry.
    # Retry on the next eligible tick if either leg is unavailable.
    target = filter("delta", 0.20, tolerance=0.05)
    call = option_chain("NIFTY", expiry.date, "CE", target)
    put = option_chain("NIFTY", expiry.date, "PE", target)
    if call == None or put == None:
        return

    # Trades execute sequentially, so check both prices before selling.
    call_bar = current_bar(ctx, call)
    put_bar = current_bar(ctx, put)
    if call_bar == None or put_bar == None:
        return

    # Negative units sell one lot. Save the original contracts for exit.
    place_trade(call, -get_lot_size(call), call_bar.open)
    place_trade(put, -get_lot_size(put), put_bar.open)
    ctx.state["legs"] = [call, put]


def close_strangle(ctx):
    # Retry each missing exit candle independently through the last tick.
    # A leg without an exit candle remains open in the results.
    for symbol in ctx.state.get("legs", []):
        position = get_positions(symbol)[0]
        if position.quantity == 0:
            continue
        candle = current_bar(ctx, symbol)
        if candle != None:
            place_trade(symbol, -position.quantity, candle.open)

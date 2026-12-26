# Monthly NIFTY short strangle. Sell one call and one put at 09:30 IST
# with 45 calendar days to expiry. Buy both back from 15:15 IST at 21 DTE.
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
            end_date=date.add(expiry.date, -EXIT_DTE),
            on_candle=trade,
        )


def trade(ctx):
    # Exact calendar dates only. For a Tuesday expiry, 45 DTE is Saturday,
    # so there is no entry unless that Saturday has a trading session.
    expiry = ctx.state["expiry"]
    dte = expiry.get_dte(ctx.tick_date)
    if dte == ENTRY_DTE and ctx.tick_time == "09:30":
        open_strangle(ctx, expiry)
    elif dte == EXIT_DTE and ctx.tick_time >= "15:15":
        close_strangle(ctx)


def open_strangle(ctx, expiry):
    # Target absolute delta 0.20 on both sides of the same expiry.
    # Skip entry if either leg falls outside the 0.15 to 0.25 range.
    target = filter("delta", 0.20, tolerance=0.05)
    call = option_chain("NIFTY", expiry.date, "CE", target)
    put = option_chain("NIFTY", expiry.date, "PE", target)
    if call == None or put == None:
        return

    # Trades execute sequentially, so check both prices before selling.
    call_bar = chart.get_candle(call)
    put_bar = chart.get_candle(put)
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
        candle = chart.get_candle(symbol)
        if candle != None:
            place_trade(symbol, -position.quantity, candle.open)

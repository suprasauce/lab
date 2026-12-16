# Expiry discovery and option selection

Topic: `option_chain`. Dates are YYYY-MM-DD strings. Unless a default is shown,
all arguments are required. Positional and keyword calls are supported. Invalid
arguments and operational errors abort execution; None/[] are normal no-match
results only in the cases specified below. No API starts external ingestion.

## options.get_expiries(underlying, start, end, expiry_type="") -> list[expiry]

Discover stored expiry dates, only during run outside simulations.

| Parameter | Type | Meaning |
|---|---|---|
| underlying | str | Nonempty exact underlying symbol. |
| start | str | Inclusive first expiry date, not first trading date. |
| end | str | Inclusive last expiry date; must be >= start. |
| expiry_type | str, optional | Default "": all rows. MONTHLY: monthly rows only. WEEKLY: weekly and monthly rows. Case-insensitive. |

Returns ascending expiry objects, or [] when no matching expiry rows exist.
Unknown underlying, invalid date/type/range, wrong lifecycle phase, and DB errors
raise errors. Discovery does not check option_chain_fetched or candle coverage.
A January expiry's 45-DTE simulation may begin in December of the preceding year.

```python
def run(ctx):
    expiries = options.get_expiries(underlying="NIFTY", start="2026-01-01", end="2026-06-30", expiry_type="MONTHLY")
    for expiry in expiries:
        ctx.state.clear()
        ctx.state["expiry"] = expiry
        simulate(date.add(expiry.date, -45), expiry.date, on_candle=trade)


def trade(ctx):
    dte = ctx.state["expiry"].get_dte(ctx.tick_date)
```

## options.get_expiry(underlying, expiry_type, offset) -> expiry or None

Callback-only nearest-expiry lookup. Required `underlying: str` (nonblank),
`expiry_type: str` (MONTHLY or WEEKLY, case-insensitive), `offset: int`; no defaults.
Base offset 0 is the nearest stored matching expiry >= ctx.tick_date, including today.
Positive/negative offsets move through stored rows relative to that base, not
calendar months/weeks. WEEKLY includes monthly rows. None means no base or the
requested offset falls outside available rows; an unknown underlying also yields
None here. Invalid arguments, outside callback, and DB failures raise errors.
Even offset -1 needs an existing on/after-date base. Re-query when rolling dates;
a cached expiry object never changes itself.

```python
# Callback fragment.
expiry = options.get_expiry(underlying="NIFTY", expiry_type="WEEKLY", offset=0)
if expiry != None:
    dte = expiry.get_dte(date=ctx.tick_date)
```

## Expiry value and expiry.get_dte(date) -> int

Frozen expiry object attributes: `date: str` (ISO), `underlying: str` (symbol).
No expiry_type, lot_size, or ID attribute. `get_dte` requires `date: str`, no default,
and returns expiry minus that calendar date in days, including weekends/holidays.
Zero on expiry, negative after expiry. Can be called in run or callback; invalid
date/type/arguments raise errors. Example: `expiry.get_dte("2026-01-01")` on an
expiry dated 2026-01-29 returns 28. Expiry values are unhashable (not dict keys).

## options.filter(type, value, tolerance=omitted) -> filter

Global immutable selection request; available during loading, run, or callback.
Required `type: str` (exactly "offset", "delta", or "price") and `value: int|float`;
no defaults for these required parameters. Optional `tolerance: int|float` applies
only to delta filters, must be finite and nonnegative, and has no distance limit
when omitted. Explicit None is invalid. Zero requires an exact computed delta
match. Wrong arguments, unsupported type, nonnumeric value, or invalid tolerance
raise errors. Target range/whole-number checks happen during selection, not construction.
Construction performs no DB access. Tolerance is validated during construction.
The result has no exposed attributes and is unhashable.

```python
selection = options.filter(type="delta", value=0.20, tolerance=0.05)
```

## options.get_trading_symbol(underlying, expiry, option_type, filter) -> str or None

Select a trading symbol, callback-only. All parameters required:

| Parameter | Type | Meaning |
|---|---|---|
| underlying | str | Nonempty exact stored underlying symbol. |
| expiry | str | ISO expiry date, e.g. expiry_object.date; not the expiry object. |
| option_type | str | Exactly "CE" or "PE". |
| filter | filter | Construct using options.filter(type, value). |

First requires a matching expiry with option_chain_fetched=true. Missing expiry
or false flag raises "option chain not available", even if some contracts exist.
The flag records ingestion completion, not uninterrupted coverage: a stored
contract can have zero candles. Historical ingestion requests expiry minus 45
calendar days through expiry inclusive; do not assume option data beyond 45 DTE.
Then selects using the **current minute's** data, without prior/later substitution.
It returns a symbol string, not a contract or candle. None means no suitable
current data/contract under the rules below. Fetch/check its candle separately.

```python
# Callback fragment.
expiry = options.get_expiry("NIFTY", "MONTHLY", 0)
if expiry != None:
    symbol = options.get_trading_symbol(underlying="NIFTY", expiry=expiry.date, option_type="CE", filter=options.filter("offset", 2))
    candle = chart.get_candle(symbol) if symbol != None else None
```

### Offset selection

Whole numeric value -40 through 40 inclusive (2 and 2.0 both valid). Current
underlying Open rounds to the nearest INR 50, midpoint upward; add offset * 50.
Positive increases strike for both CE and PE; negative decreases it. Reads the
exact stored strike/type/expiry symbol. None for missing current underlying or
missing contract. **It does not require a current option candle** to return a
symbol. Errors: fractional/out-of-range offset, nonpositive resulting strike,
underlying lookup failure, or DB failure. Strike interval is fixed at INR 50,
not inferred per underlying. No explicit post-expiry restriction in this branch.

### Delta selection

Finite absolute target 0.10 through 1 inclusive; use +0.20 for CE and PE.
Uses current-minute underlying Open and every stored matching contract's exact
current-minute option Open (no +/-40 offset limit). Computes European
Black–Scholes delta from premium-implied volatility, fixed annual rate 6%,
dividend yield 0, 365-day year, expiry at 15:30 IST. Supported IV range is
1e-8 through 5.0; candidates with invalid premiums or failed calculations are skipped.

Chooses the closest absolute delta. If tolerance is supplied, returns a symbol
only when `abs(abs(candidate_delta) - target) <= tolerance`; otherwise returns
None. For target 0.20 and tolerance 0.05, accepted absolute deltas are 0.15
through 0.25 (inclusive). With tolerance omitted there is no maximum distance
from the target, so sparse data can select a contract far from the requested delta.
Equal differences retain the first candidate: strike ascending, then contract ID.
None for missing current underlying, time at/after expiry 15:30, no candidates,
or all candidates invalid. Invalid target and repository errors raise errors.
Delta calculations are not exposed directly as a Starlark API.

### Price selection

options.filter("price", value) constructs a request, but selection raises
"price selection is not implemented" after the chain-availability check.
Do not generate price-filter strategies as though supported.

[Lifecycle](../lifecycle.md) · [Market data and look-ahead](market_data.md) · [Examples](../examples.md)

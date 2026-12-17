# Date and time

## Simulation date and time

Use `ctx.tick_date` and `ctx.tick_time` to read the simulation clock. Lab updates both
attributes before each callback to reflect the current tick in Indian Standard
Time (IST).

| Attribute | Type during a callback | Format | Example |
|---|---|---|---|
| `ctx.tick_date` | `str` | `YYYY-MM-DD` | `"2026-01-05"` |
| `ctx.tick_time` | `str` | `HH:mm` (24-hour clock) | `"09:30"` |

Both attributes are read-only. Outside a callback their value is `None`.

## Comparing dates and times

Use the same zero-padded formats in your comparisons. For example, write
`"09:30"` instead of `"9:30"` so that string comparisons follow chronological
order.

The following callback runs its trading logic only on January 5, 2026,
from 09:30 up to and including 15:15 IST.

```python
def trade(ctx):
    if ctx.tick_date != "2026-01-05":
        return
    if ctx.tick_time < "09:30" or ctx.tick_time > "15:15":
        return

    # Define trading logic
    pass
```

## Date functions

### `date.add()`

Shifts a date forward or backward by a number of calendar days. Weekends
and market holidays count toward the total.

`date.add()` is available throughout the lifecycle of a script.

#### Syntax

`date.add(date, days)`

#### Parameters

| Parameter | Type | Required | Description |
|---|---|---|---|
| `date` | `str` | Yes | Starting date in `YYYY-MM-DD` format. |
| `days` | `int` | Yes | Positive values move forward, negative values move backward, and zero keeps the original date. |

#### Returns

The resulting date as a `str` in `YYYY-MM-DD` format. An invalid date, an
incorrect argument type, or a missing or extra argument raises an error.

#### Example

```python
later = date.add("2026-01-10", 5)     # "2026-01-15"
earlier = date.add("2026-01-10", -5)  # "2026-01-05"
```

## Days to expiry

Use `expiry.get_dte(ctx.tick_date)` on an [expiry object](option_chain.md).
The signed result counts calendar days. It is zero on expiry day and negative
after expiry. Subtracting date strings directly raises an error.

[Context](context.md) · [All topics](../overview.md)

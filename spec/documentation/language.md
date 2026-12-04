# Starlark language

Topic: `language`.

Lab executes Starlark, a Python-like language, with a small set of trading APIs.
Use Starlark built-ins and the documented Lab APIs. There is no module loader for load(). Python packages, filesystem
access, network access, and module imports are not provided to strategies.

## Values and syntax

| Kind | Examples |
|---|---|
| Integer | `1`, `-1`, `45` |
| Float | `0.20`, `100.50` |
| String | `"NIFTY"`, `"09:30"`, `"2026-01-01"` |
| Boolean and missing value | `True`, `False`, `None` |
| List | `["call", "put"]` |
| Tuple | `("call", "CE")` |
| Dictionary | `{"entered": False}` |

Use indentation for function bodies, `if`/`elif`/`else`, and `for` loops.
Comments start with `#`. Use `and`, `or`, `not`, `in`, `return`, `continue`, and
`break` with their ordinary Starlark meanings. Functions can call helper functions.
Pass a function as a value when an API expects a callback.

```python
def run(ctx):
    for i in range(2):
        day = date.add("2026-01-01", i)
        ctx.state.clear()
        ctx.simulate(day, day, on_candle=trade)


def trade(ctx):
    if ctx.time < "09:30":
        return
    # Trading rules go here.
    pass
```

`range(2)` yields 0 and 1; its upper bound is excluded. For an inclusive date
range, include both endpoints when calculating the number of days.

Useful built-ins include `len`, `range`, `str`, `int`, `float`, `abs`, `min`,
`max`, `enumerate`, `zip`, `sorted`, and `reversed`. `fail("reason")` stops the
backtest with an error; `print(...)` is diagnostic output, not a result record.
The engine uses default Starlark file options: no while loops, recursion, set built-in, top-level if/for statements, or global reassignment. Do not use Python generators, `yield`, `async`/`await`, classes, or exception
handling. Handle documented missing data using `None` checks.

## Script entry point and host objects

Define `run(ctx)`. Lab calls it after loading the script. The function passed to
`ctx.simulate(..., on_candle=trade)` receives the same context during simulation.
Its name is arbitrary; the `on_candle` argument identifies its role.

Lab supplies these names:

| Name | Purpose | Reference |
|---|---|---|
| `ctx` | Argument supplied to run and simulation callbacks | [Lifecycle](lifecycle.md) |
| `date.add(date, days)` | Calendar date arithmetic | [Lifecycle](lifecycle.md) |
| `filter(type, value)` | Option-selection request constructor | [Option chain](option_chain.md) |
| `chart.ema(tradingsymbol, period, timeframe)` | EMA during a simulation callback | [Market data](market_data.md) |

Wrong Lab argument types, unknown attributes, and fail() abort execution; None is not a catch-all for errors. See the per-function contracts in the linked chapters.

`ctx` is a function argument, not a top-level global. Its attributes and methods
are limited to those documented. Candle, position, and expiry values have fixed,
read-only attributes; keep your own mutable data in `ctx.state`.

## Mutable state

Top-level globals are frozen after loading. They are suitable for constants:

```python
ENTRY_TIME = "09:30"
EXIT_TIME = "15:15"
```

Use local variables for temporary calculations and `ctx.state` for values that
must survive later callbacks. The state is a normal mutable Starlark dictionary:

```python
# Inside run or a simulation callback.
ctx.state["entered"] = False
entered = ctx.state.get("entered", False)
if "symbol" in ctx.state:
    symbol = ctx.state["symbol"]
ctx.state.update({"count": 0, "symbols": []})
```

State starts empty for a new backtest and persists across simulations. Clear it
explicitly for independent runs. See [lifecycle](lifecycle.md).

Dates and times are strings, not Python datetime objects. Compare zero-padded
ISO dates and `HH:mm` times directly, use `date.add` for date arithmetic, and
`expiry.get_dte(ctx.date)` for calendar DTE. Do not subtract date strings.

[Documentation index](overview.md)

# Starlark in Lab

Lab uses Starlark, a Python-like language with a restricted runtime. Use the
[Lab functions](scripting.md) and built-ins directly. The host provides no
module loader, Python imports, filesystem access or network API.

## Values and control flow

| Type | Examples |
|---|---|
| Integer or float | `-2`, `0.20`, `125.50` |
| String | `"NIFTY"`, `"09:30"`, `"2026-01-05"` |
| Boolean or absent value | `True`, `False`, `None` |
| List or tuple | `["CE", "PE"]`, `("NIFTY", 65)` |
| Dictionary | `{"entered": False}` |

Indent blocks under `def`, `if`, `elif`, `else` and `for`. Use `#` for comments.
Use `and`, `or`, `not`, `in`, `return`, `break` and `continue` in functions.
A helper may accept another function as a value. The end of `range` is exclusive.

```python
DAYS = 2

def run(ctx):
    for i in range(DAYS):
        day = date.add("2026-01-05", i)
        ctx.state.clear()
        simulate(day, day, on_candle=observe)

def observe(ctx):
    if ctx.tick_time < "09:30":
        return
    ctx.state["count"] = ctx.state.get("count", 0) + 1
```

## Built-ins and restrictions

- Useful built-ins include `len`, `range`, `str`, `int`, `float`, `abs`, `min`,
  `max`, `enumerate`, `zip`, `sorted` and `reversed`.
- `fail("reason")` aborts the backtest. `print` produces diagnostics only.
  Handle expected missing values with `None` or empty-list checks. Invalid API
  calls raise errors.
- Lab uses the default Starlark file options. Put loops and conditional statements
  inside functions. Avoid global reassignment, recursion, `while`, generators,
  sets, classes and Python exception handling.
- Globals are frozen after loading, including nested lists and dictionaries.
  Use locals for temporary values and [ctx.state](apis/context.md) for mutable
  strategy data. Changing a dictionary while iterating over it raises an error.
- Candle, position and expiry snapshots are read-only. `ctx` is a function
  argument. Dates and times are strings. Use [date.add](apis/date.md) to move
  between dates and `expiry.get_dte(ctx.tick_date)` to count days to expiry.

[All topics](overview.md)

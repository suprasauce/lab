# State management

Strategy state lets you store and manage data throughout a backtest. Your
strategy can use it to remember information between function calls,
simulation ticks, trading days, and simulations.

## `ctx.state`

Lab provides a mutable Starlark dictionary for storing strategy data as
key-value pairs.

### Type

`dict`

### Availability

Available in both `run(ctx)` and simulation callbacks.

### Usage

**Store data**

```python
ctx.state["entry_price"] = 100.0
ctx.state["entered"] = True
```

**Retrieve data**

```python
entry_price = ctx.state["entry_price"]
```

**Retrieve data with a default value**

Use `get()` when the key might be missing. Here, it returns `False` if the
strategy has yet to set `"entered"`.

```python
entered = ctx.state.get("entered", False)
```

**Update data**

```python
ctx.state["entry_price"] = 120.0
```

**Remove data**

```python
ctx.state.pop("entry_price")
```

## State lifecycle

Lab creates an empty state dictionary at the beginning of each backtest.
Your strategy controls when to update or remove entries.

| Event | State behaviour |
|---|---|
| Start of a backtest | Lab creates an empty dictionary. |
| New simulation tick | Entries are preserved. |
| New trading day | Entries are preserved. |
| New simulation | Entries are preserved. |
| Explicit clearing | All entries are removed. |
| End of a backtest | Lab discards the state. |

## `ctx.clear_state()`

Removes all entries from the existing strategy state dictionary.

### Syntax

```python
ctx.clear_state()
```

### Parameters

None.

### Returns

`None`

### Example

```python
ctx.state["entered"] = True
ctx.clear_state()
```

Clearing strategy state leaves positions, trades, indicators, and all other
components of [simulation state](simulation.md#simulation-state) unchanged.

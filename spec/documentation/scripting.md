# Scripting in Lab

## What is Starlark?

Starlark is a lightweight scripting language with syntax similar to Python.
Lab uses Starlark as its scripting environment and provides custom APIs that
allow strategies to access historical market data, execute trades, and manage
positions.

Using Starlark, users can define their own trading logic, including entry and
exit conditions, position sizing, and risk management rules.

## Structure of a Lab script

A Lab script typically includes an entry point and a callback function.

```python
def run(ctx):
    # Configure and run simulations
    pass


def trade(ctx):
    # Define trading logic
    pass
```

| Component | Description |
|---|---|
| `run(ctx)` | The required entry point. Lab calls it once after loading the script. |
| `trade(ctx)` | A callback for your trading logic. You can choose any name for this function. |
| `ctx` | The context object Lab passes to both functions. It provides access to Lab APIs and simulation state. |

## Lab APIs

Lab groups its APIs by the tasks they help you perform.

| Topic | Description | Reference |
|---|---|---|
| Context | Explore the attributes and methods available on the strategy context (`ctx`). | [context.md](apis/context.md) |
| State management | Store, access, and manage strategy state across simulation ticks and simulations. | [state.md](apis/state.md) |
| Simulation | Configure and run historical simulations. | [simulation.md](apis/simulation.md) |
| Callbacks | Define user-provided functions that Lab invokes during a simulation. | [callbacks.md](apis/callbacks.md) |
| Date and time | Read the simulation clock, compare dates and times, and perform date calculations. | [date_time.md](apis/date_time.md) |
| Market data | Read historical market data. | [market_data.md](apis/market_data.md) |
| Indicators | Calculate technical indicators. | [indicators.md](apis/indicators.md) |
| Trading | Execute trades and manage positions. | [trading.md](apis/trading.md) |
| Instruments | Look up instrument details such as lot size. | [instruments.md](apis/instruments.md) |
| Option chain | Find expiries and select option contracts. | [option_chain.md](apis/option_chain.md) |

[Documentation index](overview.md)

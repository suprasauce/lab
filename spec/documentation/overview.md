# Lab strategy guide

Lab runs Starlark strategies against stored historical market data. A backtest can
contain several simulations. Each simulation has its own positions, trades and
P&L. Your script chooses the dates, symbols, quantities and execution prices.

**Start with [scripting](scripting.md)** for a complete first strategy. Check
`get_available_instruments()` through MCP before choosing dates. Coverage ranges
can contain gaps. Submitting a backtest does not download data.

## Topic index

Call `get_documentation(topic="chart")` to read one chapter through MCP.
Omitting `topic` returns this overview. Use the exact names below.

| Topic | Read this chapter to |
|---|---|
| [overview](overview.md) | Choose a chapter. |
| [scripting](scripting.md) | Write a strategy and see which functions you can call at each stage. |
| [starlark](starlark.md) | Check language syntax, built-ins and restrictions. |
| [context](apis/context.md) | Read the clock and manage state across callbacks and simulations. |
| [simulation](apis/simulation.md) | Set date ranges and understand callback timing and P&L updates. |
| [chart](apis/chart.md) | Read candles and completed-bar EMAs without using future information. |
| [date](apis/date.md) | Shift dates and compare times in IST. |
| [trading](apis/trading.md) | Size orders in units, place trades and inspect positions. |
| [option_chain](apis/option_chain.md) | Discover expiries and select contracts by offset or delta. |
| [examples](examples.md) | Adapt complete strategies with entry and exit rules. |
| [results](results.md) | Query saved trades, positions and P&L histories. |
| [research_guidelines](research_guidelines.md) | Decide what to report from a backtest. |

The [MCP tool reference](../mcp.md) covers submission, status checks and result queries.

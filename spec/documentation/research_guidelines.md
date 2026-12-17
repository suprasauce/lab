# Reporting a backtest

Start with the answer to the user's question. Give the date range and the few
numbers needed to interpret it. For example, when reporting a final P&L, say
whether any positions remain open and whether you included unrealized P&L.

- Query only the fields needed for the question. Use jq to aggregate records
  before retrieving long histories. See [results](results.md) for units,
  timestamps and a working query.
- Check for missing data, overlapping simulation dates and synthetic fills
  before interpreting the result. Explain any assumption that changes the answer.
- Keep the first response short unless the user requests detail. Offer one or
  two relevant follow-up analyses and let the user choose whether to pursue them.
- When the user asks for a detailed breakdown, include enough context to
  reproduce the calculation. Avoid dumping raw JSON or every trade unless requested.

[All topics](overview.md)

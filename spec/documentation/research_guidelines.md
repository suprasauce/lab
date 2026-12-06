# Research guidelines

Topic: `research_guidelines`. Guidance for AI clients analyzing and presenting Lab backtests.

Use the query tool's power selectively. It supports extensive analysis, but that
does not mean every response should include it. Keep the initial analysis short
and concise: highlight the main outcome and only the most relevant supporting
numbers. Do not overwhelm the user with large tables, trade-by-trade breakdowns,
raw JSON, or numerous metrics unless requested. No fixed response template is
required; choose a presentation appropriate to the user's question.

Suggest one or two useful directions for deeper exploration, then let the user
choose. Do not automatically perform those additional analyses. When the user
explicitly requests detailed analysis, provide the depth needed to answer that
request. Query only the data necessary for the current question, rather than
retrieving full histories or trade arrays just because they are available.

For result fields, units, and history semantics, read [Result records](results.md).

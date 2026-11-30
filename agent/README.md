# Lab agent

Independent Python/FastAPI server with a two-node LangGraph workflow:
clarify requirements, then generate Starlark and a plain-English explanation.
It reads `../spec/starlark-api.md` into its instructions. It does not access
PostgreSQL, execute scripts, analyze results, or repair failed backtests.

From this directory, in PowerShell:

```powershell
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r requirements.txt
$env:OPENAI_API_KEY = "your-key"
$env:OPENAI_MODEL = "gpt-5.4-mini"
.\.venv\Scripts\python.exe -m uvicorn main:app --host 127.0.0.1 --port 8001 --workers 1
```

## Job API and ownership

The Go HTTP server owns users, conversations, and message history in memory.
Python stores only temporary jobs and runs the existing LangGraph workflow.
Keep Python private; it does not authenticate users or maintain conversations.

- `POST /jobs` accepts `{"messages": [...]}` (the relevant conversation history,
  including the new user prompt) and returns `202` with `{"id": "job_id"}`.
- `GET /jobs/{job_id}` returns `id`, `status`, and `content` blocks. Pending jobs
  remain available. Completed/failed jobs are **deleted when fetched**.

One consumer processes up to 64 queued jobs. Model calls have a timeout and no
automatic retries. Jobs are lost on restart; use one Python worker process.
Unread jobs have no TTL. Deleting on retrieval means a lost HTTP response can
lose that result; there is no acknowledgement/recovery protocol for this MVP.

Go exposes these user-facing routes, all requiring `X-User-ID`:

- `POST /api/conversations`
- `GET /api/conversations`
- `GET /api/conversations/{cid}`
- `POST /api/conversations/{cid}/messages` with `{"content": "Your prompt"}`
- `GET /api/conversations/{cid}/messages/{mid}`

Go appends the user message and pending assistant message, submits a job, and
keeps its ID internally on that assistant message. Only a frontend request for
that pending message triggers a Python job check. Go caches terminal results in
conversation history and clears the job ID. Subsequent reads do not call Python.
Full conversation reads return stored history without checking jobs. Concurrent
reads are serialized per conversation so only one consumes the terminal result.
Restarting Go loses conversations; restarting Python loses unconsumed jobs.

Clarifications contain text only. Generated replies contain text and an HTML
block with `data.html` (escaped script plus Run Backtest button) and `data.script`
(exact source). Scripts live in history, not separate draft storage. Follow-up
model requests extract text/source from these blocks. The consuming frontend
must sanitize the HTML and implement the button action using the backtest API.
Python does not submit backtests, analyze results, or repair failed execution.

Set `AGENT_BASE_URL=http://127.0.0.1:8001` in Go's environment. The frontend has
not been updated for these routes yet. Old turn/run/draft/save endpoints are
removed; existing backtest and strategy APIs are unchanged.

Run deterministic tests without an API key or paid requests:

```powershell
.\.venv\Scripts\python.exe -m unittest -v test_agent
```

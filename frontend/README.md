# Lab Chatbot frontend

Next.js frontend adapted from [Vercel Chatbot](https://github.com/vercel/chatbot).
Uses its sidebar/UI primitives, chat layout conventions, `useChat`, and the native
AI SDK `DefaultChatTransport`. See LICENSE and THIRD_PARTY_NOTICES.md.

## Run locally

Requires Node.js 22.12+ (or newer supported LTS) and npm.

```powershell
cd frontend
npm.cmd install
npm.cmd run dev
```

Open http://localhost:3000. Start the Python agent on port 8001 and Go server on
port 8080 separately. The frontend contains no model credentials or database
access, authentication, provider selection, uploads, or artifact execution.

Optional server-side environment variables (`.env.local` or OS environment):

```text
AGENT_BASE_URL=http://127.0.0.1:8001
GO_BASE_URL=http://127.0.0.1:8080
LAB_USER_ID=2
```

`LAB_USER_ID` is the existing development user identity, not authentication.
The server proxy forwards it as `X-User-ID`. Never put OPENAI_API_KEY here.
The Next.js proxy sends chat/history/messages and GET backtests to Python; POST
backtests goes to Go. It passes SSE streams through without buffering them into
JSON. Keep the Python/Go services private when deploying.

## Flow

- New chat starts at `/`; the first message creates the chat using a client UUID.
- `/api/chat` returns AI SDK UI message SSE v1, consumed by `useChat`.
- Explanation/clarifications use text events. Successful generation includes a
  persistent `data-script` part with `language` and complete `source`.
- The frontend displays syntax-highlighted code, Copy, and Run Backtest controls.
  No generated HTML/JavaScript is mounted. Run Backtest submits the exact source
  to Go; generated scripts are never automatically executed.
- `/chat/{id}` restores stored UI messages from `/api/messages?chatId=...`.
  A disconnected active generation can reconnect through the SDK's stream endpoint.
- Sidebar history comes from `/api/history`; titles use the first prompt.
- `/backtests` and `/backtests/{id}` retain summary, positions/trades, and saved
  script views. Pending backtest execution still uses ordinary status polling;
  chat generation does not poll.
- Chats remain in Python memory and disappear on restart. No database migration
  or duplicate Next.js chat backend is included.

## Checks

```powershell
npm.cmd run typecheck
npm.cmd test
npm.cmd run build
npm.cmd start
```

`npm test` includes a real Python SSE-to-JavaScript AI SDK compatibility test;
install `agent/requirements.txt` in the independent agent venv first, or set
AGENT_PYTHON to its interpreter. It uses a fake graph and makes no GPT requests.

Browser tests (deterministic local fixtures, no database writes or paid calls):

```powershell
npx.cmd playwright install chromium
npm.cmd run build
npx.cmd playwright test
```

They start isolated Python/Next servers on ports 18001/3100 and close them after
tests. Production never imports these fixtures. Screenshots/traces go to `.cache/`.
There is no separate lint configuration; TypeScript, build, unit/SDK and browser
checks are provided. Production needs a Node.js Next server; static hosting of
the old Vite dist folder is no longer supported.

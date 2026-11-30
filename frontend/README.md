# Lab frontend

React, TypeScript, Vite, Tailwind CSS, and Monaco Editor, connected to the existing Go backtesting API.

Requires Node.js 22.12+ (or a newer supported LTS release).

```sh
cd frontend
npm install
npm run dev
```

Open the local URL printed by Vite (normally http://localhost:5173).
On Windows PowerShell, use `npm.cmd` if execution policy blocks `npm`.

```sh
npm run build
npm run preview
```

## Backend connection

Run the Go server separately on port 8080. For strategy chat, also start the Python agent on port 8001 and set `AGENT_BASE_URL` in the Go environment; see [agent setup](../agent/README.md). Vite proxies `/api` to Go during development, so no backend CORS changes are required. Never put `OPENAI_API_KEY` in frontend configuration.

To use another backend address, copy `.env.example` to `.env.local` and change:

```text
VITE_API_PROXY_TARGET=http://localhost:8080
```

You can also set this variable in the shell. Restart Vite after changing it.
User-scoped API calls send `X-User-ID` from `src/config.ts` (currently user 2). That user must already exist in PostgreSQL; this temporary development identifier is not authentication.

The actual backend routes are unversioned (`/api/backtests`), and IDs are strings. Supported statuses are `PENDING`, `COMPLETED`, and `FAILED`.

## User flows

- **Conversations**: New Conversation creates an empty chat. The sidebar lists conversation IDs; selecting one restores its history. Prompts use the conversation message API, then poll the returned assistant message every 1.5 seconds. Polling stops on completion, failure, navigation, or a network error (Check again retries the GET). Conversations remain available across navigation/reloads until the Go server restarts.
- **Generated scripts**: Text blocks display as plain text. HTML blocks are rebuilt with a strict allowlist of `pre`, `code`, and the Run Backtest button; raw HTML, event attributes, links, and scripts are never mounted. Clicking Run Backtest submits that exact block's source through `POST /api/backtests`. Submission confirmation links to the run and My Backtests; the agent is not called again. POST requests are never automatically retried.
- **Backtest detail**: Fetches immediately and checks again every three seconds while pending, without overlapping requests. Polling stops on completion, failure, or navigation. Temporary errors during pending polling retry at the same interval; initial load errors offer a Retry button. Navigating away cancels frontend requests, not backend execution.
- **My Backtests**: Loads the user's runs in backend order, newest first. Refresh reloads manually; this page does not poll. Click a row to open its details.
- **My Strategies / Templates**: Hidden from navigation. Their page components, routes, and API clients remain in code for future work; their previous editor workflows are not connected to conversation chat.

Completed results show summary P&L and the actual backend trade fields. Monetary values are already in rupees; timestamps are displayed in the browser's local timezone. Open trades show a dash for null exit fields and P&L.

Routes: `/conversations` (default), `/conversations/:cid`, `/backtests`, and `/backtests/:id`. `/editor` redirects to Conversations. The hidden `/strategies` and `/templates` routes remain registered. Direct navigation works through Vite's SPA fallback.

Monaco and its worker are bundled locally, with no editor CDN dependency.
The DOMPurify override in `package.json` keeps Monaco's sanitizer dependency on a patched release.
For production hosting, serve `dist/`, configure an SPA fallback to `index.html` for client-side routes, and route `/api` to the Go server. The Vite development proxy is not included in the production build.

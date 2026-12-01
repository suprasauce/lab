import { defineConfig } from '@playwright/test';
import { resolve } from 'node:path';
const python = process.env.AGENT_PYTHON || resolve('../agent/.venv', process.platform === 'win32' ? 'Scripts/python.exe' : 'bin/python');
export default defineConfig({
  testDir: './tests', testMatch: '**/*.e2e.ts', workers: 1, timeout: 60000,
  outputDir: '../.cache/playwright-results',
  use: { baseURL: 'http://127.0.0.1:3100', viewport: { width: 1440, height: 900 }, trace: 'retain-on-failure' },
  webServer: [
    { command: `"${python}" -m uvicorn browser_backend:app --app-dir tests --host 127.0.0.1 --port 18001`, url: 'http://127.0.0.1:18001/openapi.json', reuseExistingServer: false },
    { command: 'node node_modules/next/dist/bin/next start --hostname 127.0.0.1 --port 3100', url: 'http://127.0.0.1:3100', reuseExistingServer: false, env: { AGENT_BASE_URL: 'http://127.0.0.1:18001', GO_BASE_URL: 'http://127.0.0.1:18001', LAB_USER_ID: '2' } },
  ],
});

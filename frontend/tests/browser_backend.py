"""Test-only agent and backtest fixtures; never used by the application."""
import asyncio
import sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'agent'))
from fastapi import Request
import database
from main import create_app
from test_agent import FakeGraph

class BrowserGraph(FakeGraph):
    async def ainvoke(self, state):
        await asyncio.sleep(3 if "Slow" in str(state["messages"][-1]) else 0.15)
        return await super().ainvoke(state)

app = create_app(BrowserGraph())
submissions = []
def detail(id, user):
    if user != 2 or id != 1: return None
    return {'id': '1', 'status': 'COMPLETED', 'script': submissions[0] if submissions else 'saved source',
            'summary': {'total_trades': 2, 'total_pnl': 125.5}, 'positions': [],
            'trades': [{'id': '1/1', 'simulation_id': '1', 'tradingsymbol': 'NIFTY',
                        'timestamp': '2026-01-01T09:30:00+05:30', 'quantity': 1, 'price': 25000}]}
database.get_backtest = detail
database.list_backtests = lambda user: [{'id': '1', 'status': 'COMPLETED', 'created_at': '2026-01-01T00:00:00Z'}] if submissions else []
@app.post('/api/backtests', status_code=202)
async def submit(request: Request):
    submissions.append((await request.json())['script'])
    return {'id': '1'}
@app.get('/test/submissions')
async def submitted(): return submissions

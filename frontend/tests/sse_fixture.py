"""Deterministic real Python SSE for the installed JavaScript SDK compatibility test."""
import json
import sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'agent'))
from fastapi.testclient import TestClient
from main import create_app
from test_agent import FakeGraph, prompt
with TestClient(create_app(FakeGraph())) as client:
    headers = {'X-User-ID': '2'}
    client.post('/api/chat', headers=headers, json=prompt())
    response = client.post('/api/chat', headers=headers, json=prompt(mid='second', text='09:15'))
    persisted = client.get('/api/messages?chatId=chat1', headers=headers).json()['messages'][-1]
    print(json.dumps({'body': response.text, 'persisted': persisted}))

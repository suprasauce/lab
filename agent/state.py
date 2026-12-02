"""One in-memory state container per application instance."""
import asyncio
from dataclasses import dataclass, field
from typing import Any

from fastapi import Request


@dataclass
class AgentState:
    conversations: dict = field(default_factory=dict)
    tasks: set[asyncio.Task] = field(default_factory=set)
    graph: Any = None


def get_state(request: Request) -> AgentState:
    return request.app.state.agent

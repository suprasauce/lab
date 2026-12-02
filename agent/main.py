"""Application lifecycle and route registration for Lab's Python agent server."""
import asyncio
from contextlib import asynccontextmanager

from fastapi import FastAPI

from controller.chat import chat
from controller.resume_chat import resume_chat
from controller.list_history import history
from controller.get_messages import messages
from controller.list_backtests import list_backtests
from controller.get_backtest import get_backtest
from state import AgentState
from validation import register_error_handlers


def create_app(graph=None):
    state = AgentState()

    @asynccontextmanager
    async def lifespan(app):
        client = None
        if graph is None:
            from workflow.graph import create_graph
            state.graph, client = create_graph()
        else:
            state.graph = graph
        try:
            yield
        finally:
            for task in list(state.tasks):
                task.cancel()
            await asyncio.gather(*state.tasks, return_exceptions=True)
            if client is not None:
                await client.close()

    app = FastAPI(lifespan=lifespan, docs_url=None, redoc_url=None)
    app.state.agent = state
    register_error_handlers(app)
    app.add_api_route("/api/history", history, methods=["GET"])
    app.add_api_route("/api/messages", messages, methods=["GET"])
    app.add_api_route("/api/chat", chat, methods=["POST"])
    app.add_api_route("/api/chat/{chat_id}/stream", resume_chat, methods=["GET"])
    app.add_api_route("/api/backtests", list_backtests, methods=["GET"])
    app.add_api_route("/api/backtests/{id}", get_backtest, methods=["GET"])
    return app


app = create_app()

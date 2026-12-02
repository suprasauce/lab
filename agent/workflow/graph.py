import os
from typing import TypedDict

from langgraph.graph import END, START, StateGraph
from openai import AsyncOpenAI

from workflow.prompts import instructions
from schemas import Clarification, GeneratedStrategy


class State(TypedDict, total=False):
    messages: list[dict]
    needs_clarification: bool
    requirements: str
    message: str
    script: str
    type: str


def create_graph():
    client = AsyncOpenAI(timeout=180, max_retries=0)
    model = os.environ.get("OPENAI_MODEL", "gpt-5.4-mini")
    prompt = instructions()

    def history(state):
        messages = [{"role": "developer", "content": prompt}]
        return messages + [
            {"role": message["role"], "content": "\n".join(
                part["text"] if part["type"] == "text" else part["data"]["source"]
                for part in message["parts"] if part["type"] in ("text", "data-script")
            )} for message in state["messages"]
        ]

    async def clarify(state):
        response = await client.responses.parse(
            model=model, input=history(state) + [{"role": "developer", "content":
                "Identify only genuinely missing or ambiguous requirements using the conversation and Lab reference. "
                "Do not reconfirm supplied rules or question documented lots semantics. "
                "If clarification or a real capability gap needs user input, set needs_clarification=true "
                "and put only those questions in message. Otherwise set needs_clarification=false. "
                "In requirements, preserve all agreed rules, including sizing units, date-range meaning, "
                "expiry selection, entry/exit timing and prices, missing-data handling, and re-entry. Do not generate code."}],
            text_format=Clarification, max_output_tokens=3000, store=False,
        )
        result = response.output_parsed
        if result is None:
            raise RuntimeError("Model did not return a clarification response")
        return {**result.model_dump(), "type": "clarification", "script": ""}

    async def generate(state):
        response = await client.responses.parse(
            model=model, input=history(state) + [{"role": "developer", "content":
                "Generate the complete strategy from the agreed requirements below, checked against the Lab reference. "
                "Preserve the user's rules; do not introduce new assumptions. Return source in script "
                "and its plain-English explanation in summary. Do not generate presentation HTML.\n"
                + state["requirements"]}],
            text_format=GeneratedStrategy, max_output_tokens=12000, store=False,
        )
        result = response.output_parsed
        if result is None or not result.script.strip() or not result.summary.strip():
            raise RuntimeError("Model did not return a complete strategy")
        return {"type": "ready", "message": result.summary, "script": result.script}

    graph = StateGraph(State)
    graph.add_node("clarify", clarify)
    graph.add_node("generate", generate)
    graph.add_edge(START, "clarify")
    graph.add_conditional_edges("clarify", lambda state: "ask" if state["needs_clarification"] else "generate",
                                {"ask": END, "generate": "generate"})
    graph.add_edge("generate", END)
    return graph.compile(), client

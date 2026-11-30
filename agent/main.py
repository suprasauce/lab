"""Single-process agent worker with temporary, consumable job results."""
import asyncio
import logging
from html import escape
from contextlib import asynccontextmanager, suppress
from uuid import uuid4

from fastapi import FastAPI, HTTPException

from schemas import JobAccepted, JobRequest, JobResponse

logger = logging.getLogger(__name__)


def text_content(text):
    return [{"type": "text", "data": {"text": text}}]


def script_content(script):
    return {"type": "html", "data": {
        "html": '<pre><code>' + escape(script) + '</code></pre>'
                '<button type="button" data-action="run-backtest">Run Backtest</button>',
        "script": script,
    }}


def create_app(graph=None):
    jobs = {}
    queue = asyncio.Queue(maxsize=64)

    async def work():
        while True:
            job_id = await queue.get()
            job = jobs[job_id]
            try:
                result = await app.state.graph.ainvoke({
                    "messages": job["messages"],
                })
                content = text_content(result["message"])
                if result["type"] == "ready":
                    if not result["script"].strip():
                        raise ValueError("Generated script is empty")
                    content.append(script_content(result["script"]))
                job.update(status="COMPLETED", content=content)
                del job["messages"]
            except Exception as error:
                logger.error("Agent turn failed (%s)", type(error).__name__)
                job.update(status="FAILED", content=text_content("Strategy generation failed. Please try again."))
                del job["messages"]
            finally:
                queue.task_done()

    @asynccontextmanager
    async def lifespan(app):
        client = None
        if graph is None:
            from graph import create_graph
            app.state.graph, client = create_graph()
        else:
            app.state.graph = graph
        worker = asyncio.create_task(work())
        try:
            yield
        finally:
            worker.cancel()
            with suppress(asyncio.CancelledError):
                await worker
            if client is not None:
                await client.close()

    app = FastAPI(lifespan=lifespan, docs_url=None, redoc_url=None)

    @app.post("/jobs", status_code=202, response_model=JobAccepted)
    async def submit(body: JobRequest):
        if queue.full():
            raise HTTPException(503, "Agent queue is full; try again later")
        job_id = uuid4().hex
        jobs[job_id] = {"id": job_id, "status": "PENDING", "content": [],
                        "messages": [message.model_dump(exclude_none=True) for message in body.messages]}
        queue.put_nowait(job_id)
        return {"id": job_id}

    @app.get("/jobs/{job_id}", response_model=JobResponse)
    async def get_job(job_id: str):
        job = jobs.get(job_id)
        if job is None:
            raise HTTPException(404, "Job not found")
        response = JobResponse.model_validate(job)
        if job["status"] != "PENDING":
            del jobs[job_id]
        return response

    return app


app = create_app()

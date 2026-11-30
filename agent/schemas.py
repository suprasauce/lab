from typing import Literal

from pydantic import BaseModel, Field


class Clarification(BaseModel):
    needs_clarification: bool
    message: str
    requirements: str


class GeneratedStrategy(BaseModel):
    summary: str
    script: str


class TextData(BaseModel):
    text: str


class TextContent(BaseModel):
    type: Literal["text"] = "text"
    data: TextData


class HTMLData(BaseModel):
    html: str
    script: str


class HTMLContent(BaseModel):
    type: Literal["html"] = "html"
    data: HTMLData


class ConversationMessage(BaseModel):
    id: int
    role: Literal["user", "assistant"]
    status: Literal["PENDING", "COMPLETED", "FAILED"] | None = None
    content: list[TextContent | HTMLContent]


class JobRequest(BaseModel):
    messages: list[ConversationMessage] = Field(min_length=1)


class JobAccepted(BaseModel):
    id: str


class JobResponse(JobAccepted):
    status: Literal["PENDING", "COMPLETED", "FAILED"]
    content: list[TextContent | HTMLContent]

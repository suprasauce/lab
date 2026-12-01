from typing import Literal

from pydantic import BaseModel, Field, field_validator


class Clarification(BaseModel):
    needs_clarification: bool
    message: str
    requirements: str


class GeneratedStrategy(BaseModel):
    summary: str
    script: str


class TextPart(BaseModel):
    type: Literal["text"]
    text: str = Field(min_length=1, max_length=20000)


class UserMessage(BaseModel):
    id: str = Field(min_length=1, max_length=128)
    role: Literal["user"]
    parts: list[TextPart] = Field(min_length=1, max_length=1)

    @field_validator("parts")
    @classmethod
    def nonblank(cls, parts):
        if not parts[0].text.strip():
            raise ValueError("message must not be blank")
        return parts


class ChatRequest(BaseModel):
    id: str = Field(min_length=1, max_length=128)
    message: UserMessage
    selectedChatModel: str | None = None
    selectedVisibilityType: Literal["private"] = "private"

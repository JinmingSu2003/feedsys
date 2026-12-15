from typing import Annotated, Literal

from pydantic import BaseModel, ConfigDict, Field
from typing_extensions import TypedDict


class ToolArgs(TypedDict, total=False):
    keyword: str
    video_index: Annotated[int, Field(ge=1, strict=True)]
    limit: Annotated[int, Field(ge=1, strict=True)]


class ToolCall(TypedDict):
    name: Literal["search_video", "video_description", "video_summary", "watch_history"]
    args: ToolArgs


class IntentionOutput(BaseModel):
    model_config = ConfigDict(extra="forbid")

    intention: Literal["chat", "need_tool_calls", "clarify"]
    rewritten_query: str
    tool_calls: list[ToolCall] = Field(default_factory=list)

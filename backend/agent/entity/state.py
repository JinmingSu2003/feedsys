from typing import Literal

from pydantic import BaseModel, JsonValue

from .intention import ToolCall


class ToolResult(BaseModel):
    name: str
    success: bool
    data: dict[str, JsonValue] | list[JsonValue] | None = None
    error: str | None = None


class Message(BaseModel):
    role: Literal["system", "user", "tool", "assistant"]
    thread_id: str = ""
    vide_id: str = ""
    content: str = ""
    # 一条工具消息保存一次实际执行的调用及其结果。
    tool_call: ToolCall | None = None
    tool_result: ToolResult | None = None

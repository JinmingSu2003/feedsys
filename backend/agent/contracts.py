

"""Go 网关的聊天请求和视频工具的 HTTP 响应。"""

from typing import Annotated, Literal

from pydantic import AwareDatetime, BaseModel, ConfigDict, Field, StringConstraints


GoID = Annotated[int, Field(strict=True, gt=0, le=2**64 - 1)]


class ChatRequest(BaseModel):
    """One authenticated turn forwarded by Go."""

    model_config = ConfigDict(extra="forbid")
    user_id: GoID
    message: str
    video_id: GoID | None
    # video_summary:str|None


class VideoSummary(BaseModel):
    video_id: GoID
    status: Literal["pending", "processing", "ready", "failed"]
    summary: str | None


class VideoMatch(BaseModel):
    video_id: GoID
    title: str
    description: str


class WatchedVideo(BaseModel):
    video_id: GoID
    title: str
    watch_time: AwareDatetime

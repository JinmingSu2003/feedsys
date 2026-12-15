"""本地模拟视频搜索，按标题和简介匹配关键词。"""

import unicodedata
from collections.abc import Sequence

from ..chat.agentstate import AgentState
from ..chat.node.memory import latest_tool_result
from ..contracts import VideoMatch
from ..entity import ToolArgs, ToolResult
from .basetool import BaseTool, ToolError


MOCK_VIDEOS = (
    VideoMatch(video_id=101, title="犁式刹车", description="滑雪入门，学习如何减速和刹停。"),
    VideoMatch(video_id=102, title="平行转弯", description="滑雪入门，用重心转移控制转弯方向。"),
    VideoMatch(video_id=103, title="初上雪道", description="滑雪入门，认识雪道标志和基本礼仪。"),
    VideoMatch(video_id=201, title="家常火锅", description="美食教程，制作清汤锅底和蘸料。"),
    VideoMatch(video_id=202, title="红烧肉", description="美食教程，炒糖色和慢炖的技巧。"),
    VideoMatch(video_id=203, title="蛋炒饭", description="美食教程，如何让米饭粒粒分明。"),
    VideoMatch(video_id=301, title="Go 并发入门", description="用 goroutine 和 channel 实现并发任务。"),
)


def _normalize(text: str) -> str:
    return unicodedata.normalize("NFKC", text).strip().casefold()


class SearchVideoTool(BaseTool):
    name = "search_video"

    def __init__(self, videos: Sequence[VideoMatch] = MOCK_VIDEOS):
        self.videos = tuple(videos)

    async def run(self, args: ToolArgs, state: AgentState) -> ToolResult:
        keyword = _normalize(args.get("keyword", ""))
        if not keyword:
            raise ToolError("请提供想搜索的视频关键词。")

        terms = keyword.split()
        limit = args.get("limit")
        matches = []
        for video in self.videos:
            text = _normalize(f"{video.title} {video.description}")
            if all(term in text for term in terms):
                matches.append(video)
                if len(matches) == limit:
                    break

        return ToolResult(
            name=self.name, success=True, data=[video.model_dump() for video in matches]
        )


def latest_search_matches(state: AgentState) -> list[VideoMatch]:
    result = latest_tool_result(state, SearchVideoTool.name)
    if result is None or not result.success or not isinstance(result.data, list):
        return []
    return [VideoMatch.model_validate(item) for item in result.data]

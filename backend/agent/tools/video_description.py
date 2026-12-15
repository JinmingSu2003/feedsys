from ..chat.agentstate import AgentState
from ..entity import ToolArgs, ToolResult
from .basetool import BaseTool, ToolError
from .search_video import latest_search_matches


class VideoDescriptionTool(BaseTool):
    """从上一次搜索的有序结果中读取简介。"""

    name = "video_description"

    async def run(self, args: ToolArgs, state: AgentState) -> ToolResult:
        videos = latest_search_matches(state)
        index = args.get("video_index")
        if index is None:
            raise ToolError("请说明想查看搜索结果中第几个视频的简介。")
        if not 1 <= index <= len(videos):
            raise ToolError("上次搜索列表中没有这个序号，请重新选择。")
        video = videos[index - 1]
        return ToolResult(name=self.name, success=True, data=video.model_dump())

from .basetool import BaseTool
from .search_video import SearchVideoTool
from .video_description import VideoDescriptionTool


class ToolRegistry:
    def __init__(self, *tools: BaseTool):
        self._tools: dict[str, BaseTool] = {}
        for tool in tools:
            self.register(tool)

    def register(self, tool: BaseTool) -> None:
        if not tool.name.strip():
            raise ValueError("工具名不能为空")
        if tool.name in self._tools:
            raise ValueError(f"工具已注册 {tool.name}")
        self._tools[tool.name] = tool

    def get(self, name: str) -> BaseTool | None:
        return self._tools.get(name)


def default_registry() -> ToolRegistry:
    return ToolRegistry(SearchVideoTool(), VideoDescriptionTool())

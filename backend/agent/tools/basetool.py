from abc import ABC, abstractmethod

from ..chat.agentstate import AgentState
from ..entity import ToolArgs, ToolResult


class ToolError(Exception):
    """可以交给回答节点处理的工具错误。"""


class BaseTool(ABC):
    name: str

    @abstractmethod
    async def run(self, args: ToolArgs, state: AgentState) -> ToolResult:
        """读取本次调用的参数和前序步骤的结果，由 Tools 节点统一更新状态。"""

import logging

from ...tools import ToolError, ToolRegistry, ToolResult, default_registry
from ..agentstate import AgentState


logger = logging.getLogger(__name__)


class Tools:
    def __init__(self, registry: ToolRegistry | None = None) -> None:
        self.registry = registry if registry is not None else default_registry()

    async def __call__(self, state: AgentState) -> AgentState:
        calls = state.get("Tool_calls", [])
        results: list[ToolResult] = []
        update: AgentState = {"Tool_results": results, "Pass_tools": False}
        if state.get("Pass_fence") is not True or not calls:
            return update

        # 节点返回前 LangGraph 不合并状态，显式传入已经执行完的步骤。
        for call in calls:
            name = call["name"]
            tool = self.registry.get(name)
            try:
                if tool is None:
                    raise ToolError("暂不支持这项查询。")
                result = await tool.run(call["args"], {**state, **update})
            except ToolError as exc:
                result = ToolResult(name=name, success=False, error=str(exc))
            except Exception:
                logger.exception("工具 %s 执行失败", name)
                result = ToolResult(name=name, success=False, error="工具暂时不可用，请稍后重试。")

            results.append(result)
            if not result.success:
                return update

        update["Pass_tools"] = True
        return update

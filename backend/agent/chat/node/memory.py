from functools import partial

from langchain_core.runnables import RunnableConfig

from ...entity import Message, ToolResult
from ..agentstate import AgentState


def latest_tool_result(state: AgentState, name: str) -> ToolResult | None:
    """先查本轮，再查历史。最近一次的空结果或失败也会覆盖旧结果。"""
    for result in reversed(state.get("Tool_results", [])):
        if result.name == name:
            return result
    for message in reversed(state.get("History", [])):
        result = message.tool_result
        if message.role == "tool" and result is not None and result.name == name:
            return result
    return None


class Memory:
    def __call__(self, state: AgentState) -> AgentState:
        """从上轮检查点或外部传入的历史恢复会话，只清空本轮字段。"""
        return {
            "History": [Message.model_validate(msg) for msg in state.get("History", [])],
            "intention": "",
            "Rewritten_query": "",
            "Tool_calls": [],
            "Tool_results": [],
            "Pass_tools": False,
            "Answer": "",
        }

    def save(self, state: AgentState, config: RunnableConfig) -> AgentState:
        thread_id = config.get("configurable", {}).get("thread_id") or state.get("Session_id", "")
        message = partial(Message, thread_id=str(thread_id), vide_id=state.get("Video_id", ""))
        history = list(state.get("History", []))
        history.append(message(role="user", content=state.get("User_input", "")))
        # 失败后未执行的计划步骤没有对应结果，不写入历史。
        for call, result in zip(state.get("Tool_calls", []), state.get("Tool_results", [])):
            history.append(message(role="tool", tool_call=call, tool_result=result))
        answer = state.get("Answer")
        if answer:
            history.append(message(role="assistant", content=answer))
        return {"History": history}

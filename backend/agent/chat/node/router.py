from typing import Literal

from ..agentstate import AgentState


def route_after_fence(state: AgentState) -> Literal["refuse", "intent"]:
    if state.get("Pass_fence") is True:
        return "intent"
    return "refuse"


def route_after_intent(state: AgentState) -> Literal["tools", "answer", "refuse"]:
    intent = state.get("intention")
    if intent == "need_tool_calls" and state.get("Tool_calls"):
        return "tools"
    if intent in {"chat", "clarify"}:
        return "answer"
    return "refuse"

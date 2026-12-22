from typing import Literal

from ..agentstate import AgentState


def route_after_fence(state: AgentState) -> Literal["refuse", "intent", "answer"]:
    if state.get("Pass_fence") is not True:
        return "refuse"
    # The search page already supplied its ordered results. Avoid the demo search tool.
    return "answer" if state.get("Search_context") else "intent"


def route_after_intent(state: AgentState) -> Literal["tools", "answer", "refuse"]:
    intent = state.get("intention")
    if intent == "need_tool_calls" and state.get("Tool_calls"):
        return "tools"
    if intent in {"chat", "clarify"}:
        return "answer"
    return "refuse"

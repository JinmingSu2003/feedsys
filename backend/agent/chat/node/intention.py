from langchain_core.exceptions import OutputParserException
from pydantic import ValidationError

from ...entity import IntentionOutput
from ...model import ModelProvider
from ...prompts.intention import INTENTION_PROMPT
from ...tools.search_video import latest_search_matches
from ..agentstate import AgentState


class Intention:
    def __init__(self, model: ModelProvider):
        self.model = model.chat_model.with_structured_output(
            IntentionOutput,
            method="function_calling",
        )

    async def __call__(self, state: AgentState) -> AgentState:
        user_input = state.get("User_input", "").strip()
        history = state.get("History", [])

        messages = [
            ("system", INTENTION_PROMPT),
        ]

        for msg in history[-10:]:
            if msg.role in ("user", "assistant"):
                messages.append((msg.role, msg.content))

        videos = latest_search_matches(state)
        if videos:
            titles = "\n".join(f"{i}. {video.title}" for i, video in enumerate(videos, 1))
            messages.append(("assistant", f"上次搜索结果\n{titles}"))

        messages.append(("user", user_input))

        try:
            output = await self.model.ainvoke(messages)
        except (OutputParserException, ValidationError):
            output = None
        if not isinstance(output, IntentionOutput):
            return {"intention": "refuse", "Rewritten_query": "", "Tool_calls": []}

        intent = output.intention
        if intent == "need_tool_calls" and not output.tool_calls:
            intent = "clarify"
        return {
            "intention": intent,
            "Rewritten_query": output.rewritten_query,
            "Tool_calls": output.tool_calls if intent == "need_tool_calls" else [],
        }

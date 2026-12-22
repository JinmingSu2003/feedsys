from openai import APIError

from ..agentstate import AgentState
from ...model import ModelProvider
from ...prompts.answer import ANSWER_PROMPT, SEARCH_PROMPT


def refuse(state: AgentState) -> AgentState:
    return {"Answer": "抱歉，我无法回答这个问题。"}


class Answer:
    def __init__(self, model: ModelProvider):
        self.model = model

    async def __call__(self, state: AgentState) -> AgentState:
        user_input = state.get("User_input", "").strip()
        history = state.get("History", [])
        tools_res = state.get("Tool_results", [])

        page = state.get("Search_context")
        prompt = f"{ANSWER_PROMPT}\n\n{SEARCH_PROMPT}" if page else ANSWER_PROMPT
        messages = [("system", prompt)]

        # 历史对话
        for msg in history[-10:]:
            if msg.role in ("user", "assistant"):
                messages.append((msg.role, msg.content))

        # 本轮工具执行结果
        if tools_res:
            context = "\n".join(
                res.model_dump_json() for res in tools_res
            )
            user_input += f"\n\n本轮工具执行结果：\n{context}"

        if page:
            messages.append(("user", f"搜索页数据（JSON）\n{page}"))
        messages.append(("user", user_input))

        try:
            reply = await self.model.ainvoke(messages)
        except (APIError, TimeoutError, ValueError):
            if page:
                raise
            return {"Answer": "当前不在线哦"}

        return {"Answer": reply}

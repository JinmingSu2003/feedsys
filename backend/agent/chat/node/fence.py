"""LangGraph 输入检查节点。"""

import unicodedata
from collections.abc import Iterable
from pathlib import Path

from ..agentstate import AgentState


WORD_FILE = Path(__file__).with_name("sensitive_words.txt")


def _normalize(text: str) -> str:
    return unicodedata.normalize("NFKC", text).strip().casefold()


class Fence:
    def __init__(self, sensitive_words: Iterable[str] | None = None) -> None:
        if sensitive_words is None:
            sensitive_words = WORD_FILE.read_text(encoding="utf-8-sig").splitlines()
        elif isinstance(sensitive_words, str):
            sensitive_words = (sensitive_words,)
        self.sensitive_words = tuple(
            word for word in map(_normalize, sensitive_words) if word
        )

    async def __call__(self, state: AgentState) -> AgentState:
        message = state.get("User_input")
        if not isinstance(message, str):
            return {"Pass_fence": False}

        text = _normalize(message)
        passed = bool(text) and not any(word in text for word in self.sensitive_words)
        return {"Pass_fence": passed}

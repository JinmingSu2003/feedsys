"""给聊天节点提供统一的文本生成接口。"""

from abc import ABC, abstractmethod
from collections.abc import AsyncIterator, Iterator
from typing import Any

from langchain_core.language_models import BaseChatModel, LanguageModelInput
from langchain_core.messages import AIMessage


def _text(message: AIMessage, *, partial: bool = False) -> str:
    reason = message.response_metadata.get("finish_reason")
    if reason in {"length", "content_filter", "tool_calls", "function_call"}:
        raise ValueError(f"模型未返回完整的文本回答，结束原因为 {reason}")
    text = str(message.text)
    if not partial and not text.strip():
        raise ValueError("模型返回了空回答")
    return text


class ModelProvider(ABC):
    @property
    @abstractmethod
    def chat_model(self) -> BaseChatModel:
        """需要绑定工具或获取完整消息时，直接使用底层模型。"""

    def invoke(self, messages: LanguageModelInput, **kwargs: Any) -> str:
        return _text(self.chat_model.invoke(messages, **kwargs))

    async def ainvoke(self, messages: LanguageModelInput, **kwargs: Any) -> str:
        return _text(await self.chat_model.ainvoke(messages, **kwargs))

    def stream(self, messages: LanguageModelInput, **kwargs: Any) -> Iterator[str]:
        has_text = False
        for chunk in self.chat_model.stream(messages, **kwargs):
            text = _text(chunk, partial=True)
            if text:
                has_text = has_text or bool(text.strip())
                yield text
        if not has_text:
            raise ValueError("模型返回了空回答")

    async def astream(self, messages: LanguageModelInput, **kwargs: Any) -> AsyncIterator[str]:
        has_text = False
        async for chunk in self.chat_model.astream(messages, **kwargs):
            text = _text(chunk, partial=True)
            if text:
                has_text = has_text or bool(text.strip())
                yield text
        if not has_text:
            raise ValueError("模型返回了空回答")

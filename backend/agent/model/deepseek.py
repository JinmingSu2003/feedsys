"""通过项目配置的 OpenAI 兼容接口调用 DeepSeek。"""

import os
from pathlib import Path

from dotenv import dotenv_values
from langchain_openai import ChatOpenAI
from pydantic import SecretStr

from .model_provider import ModelProvider


ENV_FILE = Path(__file__).resolve().parents[2] / ".env"


class DeepSeekModel(ModelProvider):
    def __init__(
        self,
        model: str | None = None,
        *,
        base_url: str | None = None,
        api_key: str | None = None,
        timeout: float = 45,
        max_retries: int = 1,
    ) -> None:
        # 显式参数优先，其次是环境变量，最后读取 backend/.env。
        defaults = dotenv_values(ENV_FILE)

        def required(name: str, value: str | None) -> str:
            if value is None:
                value = os.environ.get(name, defaults.get(name))
            if not value or not value.strip():
                raise ValueError(f"缺少模型配置 {name}")
            return value.strip()

        self._chat_model = ChatOpenAI(
            model=required("MODEL_NAME", model),
            base_url=required("OPENAI_BASE_URL", base_url),
            api_key=SecretStr(required("OPENAI_API_KEY", api_key)),
            timeout=timeout,
            max_retries=max_retries,
        )

    @property
    def chat_model(self) -> ChatOpenAI:
        return self._chat_model

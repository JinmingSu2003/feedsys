"""保留原有的 python -m agent.agent_api.grpc_server 启动入口。"""

import asyncio

from .app import AgentService, serve

__all__ = ["AgentService", "serve"]


if __name__ == "__main__":
    asyncio.run(serve())

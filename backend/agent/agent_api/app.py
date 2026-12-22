import asyncio
import json
import logging
import os
from contextlib import asynccontextmanager
from pathlib import Path
from weakref import WeakValueDictionary

import aiosqlite
import grpc
from dotenv import load_dotenv
from langgraph.checkpoint.serde.jsonplus import JsonPlusSerializer
from langgraph.checkpoint.sqlite.aio import AsyncSqliteSaver
from langgraph.graph.state import CompiledStateGraph
from openai import APITimeoutError
from pydantic import ValidationError

from ..chat.agentstate import AgentState
from ..chat.graph import make_graph
from ..contracts import ChatRequest
from ..entity import Message, ToolResult
from ..model import ModelProvider
from ..rpc import agent_pb2, agent_pb2_grpc


logger = logging.getLogger(__name__)
BACKEND_DIR = Path(__file__).resolve().parents[2]
ADDRESS = "127.0.0.1:50051"


class AgentService(agent_pb2_grpc.AgentServiceServicer):
    def __init__(self, graph: CompiledStateGraph):
        self.graph = graph
        self.locks: WeakValueDictionary[str, asyncio.Lock] = WeakValueDictionary()

    async def Chat(self, request: agent_pb2.ChatRequest, context: grpc.aio.ServicerContext):
        try:
            body = ChatRequest(
                user_id=request.user_id,
                message=request.message,
                video_id=request.video_id if request.HasField("video_id") else None,
            )
        except ValidationError:
            return await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "用户或视频 ID 无效。")

        thread_id = f"{body.user_id}:{body.video_id}"
        if request.HasField("search"):
            thread_id = f"{body.user_id}:search:{request.search.session_id}"
        state: AgentState = {
            "Session_id": thread_id,
            "User_id": str(body.user_id),
            "User_input": body.message,
        }
        if request.HasField("search"):
            # Keep result metadata separate from the user's question and conversation history.
            state["Search_context"] = json.dumps({
                "keyword": request.search.keyword,
                "videos": [
                    {"position": i, "title": v.title, "author": v.author,
                     "description": v.description, "summary": v.summary}
                    for i, v in enumerate(request.search.videos, 1)
                ],
            }, ensure_ascii=False)
        elif body.video_id is not None:
            state["Video_id"] = str(body.video_id)

        # 同一会话串行读写检查点，不同用户和视频可并发处理。
        lock = self.locks.setdefault(thread_id, asyncio.Lock())
        try:
            async with lock:
                result = await self.graph.ainvoke(
                    state,
                    config={"configurable": {"thread_id": thread_id}},
                    durability="exit",
                )
            content = result.get("Answer")
            if not isinstance(content, str) or not content.strip():
                raise ValueError("对话图未返回有效回答")
        except (TimeoutError, APITimeoutError):
            return await context.abort(grpc.StatusCode.DEADLINE_EXCEEDED, "聊天服务响应超时。")
        except Exception:
            logger.exception("对话执行失败")
            return await context.abort(grpc.StatusCode.INTERNAL, "本轮对话未完成。")

        return agent_pb2.ChatResponse(content=content)


@asynccontextmanager
async def create_service(data_dir: Path, model: ModelProvider | None = None):
    """服务启动时创建一次模型和图，在所有请求结束后再关闭 SQLite。"""
    data_dir.mkdir(parents=True, exist_ok=True)
    serde = JsonPlusSerializer(allowed_msgpack_modules=[Message, ToolResult])
    async with aiosqlite.connect(data_dir / "sessions.sqlite3") as conn:
        saver = AsyncSqliteSaver(conn, serde=serde)
        graph = make_graph(model=model, checkpointer=saver)
        yield AgentService(graph)


async def serve():
    load_dotenv(BACKEND_DIR / ".env")
    data_dir = BACKEND_DIR / os.getenv("FEED_DATA_DIR", ".feed-agent")
    async with create_service(data_dir) as service:
        server = grpc.aio.server()
        agent_pb2_grpc.add_AgentServiceServicer_to_server(service, server)
        server.add_insecure_port(ADDRESS)
        await server.start()
        print(f"Agent gRPC 正在监听 {ADDRESS}", flush=True)
        try:
            await server.wait_for_termination()
        finally:
            await server.stop(grace=5)


if __name__ == "__main__":
    asyncio.run(serve())

from langgraph.checkpoint.base import BaseCheckpointSaver
from langgraph.graph import END, START, StateGraph

from ..model import DeepSeekModel, ModelProvider
from ..tools import ToolRegistry
from .agentstate import AgentState
from .node.answer import Answer, refuse
from .node.fence import Fence
from .node.intention import Intention
from .node.memory import Memory
from .node.router import route_after_fence, route_after_intent
from .node.tools import Tools


def make_graph(
    model: ModelProvider | None = None,
    registry: ToolRegistry | None = None,
    *,
    checkpointer: BaseCheckpointSaver | None = None,
):
    provider = model if model is not None else DeepSeekModel()
    graph = StateGraph(AgentState)
    memory = Memory()

    graph.add_node("memory", memory)
    graph.add_node("fence", Fence())
    graph.add_node("refuse", refuse)
    graph.add_node("intent", Intention(provider))
    graph.add_node("tools", Tools(registry))
    graph.add_node("answer", Answer(provider))
    graph.add_node("save_memory", memory.save)

    graph.add_edge(START, "memory")
    graph.add_edge("memory", "fence")
    graph.add_conditional_edges("fence", route_after_fence)
    graph.add_conditional_edges("intent", route_after_intent)
    graph.add_edge("tools", "answer")
    graph.add_edge("answer", "save_memory")
    graph.add_edge("save_memory", END)
    graph.add_edge("refuse", END)
    return graph.compile(checkpointer=checkpointer)

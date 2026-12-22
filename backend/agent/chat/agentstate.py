from typing import TypedDict

from ..entity import Message, ToolCall, ToolResult


class AgentState(TypedDict,total=False):
    Session_id:str
    User_id:str
    User_name:str
    Video_id:str
    Search_context: str
    # Summary:str
    History:list[Message]

    User_input:str
    
    intention:str
    Rewritten_query: str

    Tool_calls: list[ToolCall]
    Tool_results: list[ToolResult]
    Answer:str

    Pass_fence:bool
    Pass_tools:bool
    Cost_time:list[str|int]


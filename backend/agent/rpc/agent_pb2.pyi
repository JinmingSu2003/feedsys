from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class ChatRequest(_message.Message):
    __slots__ = ("user_id", "message", "video_id", "search")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    VIDEO_ID_FIELD_NUMBER: _ClassVar[int]
    SEARCH_FIELD_NUMBER: _ClassVar[int]
    user_id: int
    message: str
    video_id: int
    search: SearchContext
    def __init__(self, user_id: _Optional[int] = ..., message: _Optional[str] = ..., video_id: _Optional[int] = ..., search: _Optional[_Union[SearchContext, _Mapping]] = ...) -> None: ...

class SearchContext(_message.Message):
    __slots__ = ("session_id", "keyword", "videos")
    SESSION_ID_FIELD_NUMBER: _ClassVar[int]
    KEYWORD_FIELD_NUMBER: _ClassVar[int]
    VIDEOS_FIELD_NUMBER: _ClassVar[int]
    session_id: str
    keyword: str
    videos: _containers.RepeatedCompositeFieldContainer[SearchVideo]
    def __init__(self, session_id: _Optional[str] = ..., keyword: _Optional[str] = ..., videos: _Optional[_Iterable[_Union[SearchVideo, _Mapping]]] = ...) -> None: ...

class SearchVideo(_message.Message):
    __slots__ = ("title", "author", "description", "summary")
    TITLE_FIELD_NUMBER: _ClassVar[int]
    AUTHOR_FIELD_NUMBER: _ClassVar[int]
    DESCRIPTION_FIELD_NUMBER: _ClassVar[int]
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    title: str
    author: str
    description: str
    summary: str
    def __init__(self, title: _Optional[str] = ..., author: _Optional[str] = ..., description: _Optional[str] = ..., summary: _Optional[str] = ...) -> None: ...

class ChatResponse(_message.Message):
    __slots__ = ("content",)
    CONTENT_FIELD_NUMBER: _ClassVar[int]
    content: str
    def __init__(self, content: _Optional[str] = ...) -> None: ...

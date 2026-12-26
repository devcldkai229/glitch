from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class CheckRequest(_message.Message):
    __slots__ = ("user_id", "channel_id", "need")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    CHANNEL_ID_FIELD_NUMBER: _ClassVar[int]
    NEED_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    channel_id: str
    need: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, user_id: _Optional[str] = ..., channel_id: _Optional[str] = ..., need: _Optional[_Iterable[str]] = ...) -> None: ...

class Decision(_message.Message):
    __slots__ = ("channel_id", "allowed", "bits", "missing", "community_id", "channel_type", "channel_state", "slowmode_seconds", "muted_until_unix_ms", "policy_version", "permission_version", "roles_version", "ttl_ms")
    CHANNEL_ID_FIELD_NUMBER: _ClassVar[int]
    ALLOWED_FIELD_NUMBER: _ClassVar[int]
    BITS_FIELD_NUMBER: _ClassVar[int]
    MISSING_FIELD_NUMBER: _ClassVar[int]
    COMMUNITY_ID_FIELD_NUMBER: _ClassVar[int]
    CHANNEL_TYPE_FIELD_NUMBER: _ClassVar[int]
    CHANNEL_STATE_FIELD_NUMBER: _ClassVar[int]
    SLOWMODE_SECONDS_FIELD_NUMBER: _ClassVar[int]
    MUTED_UNTIL_UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    POLICY_VERSION_FIELD_NUMBER: _ClassVar[int]
    PERMISSION_VERSION_FIELD_NUMBER: _ClassVar[int]
    ROLES_VERSION_FIELD_NUMBER: _ClassVar[int]
    TTL_MS_FIELD_NUMBER: _ClassVar[int]
    channel_id: str
    allowed: bool
    bits: str
    missing: _containers.RepeatedScalarFieldContainer[str]
    community_id: str
    channel_type: str
    channel_state: str
    slowmode_seconds: int
    muted_until_unix_ms: int
    policy_version: int
    permission_version: int
    roles_version: int
    ttl_ms: int
    def __init__(self, channel_id: _Optional[str] = ..., allowed: _Optional[bool] = ..., bits: _Optional[str] = ..., missing: _Optional[_Iterable[str]] = ..., community_id: _Optional[str] = ..., channel_type: _Optional[str] = ..., channel_state: _Optional[str] = ..., slowmode_seconds: _Optional[int] = ..., muted_until_unix_ms: _Optional[int] = ..., policy_version: _Optional[int] = ..., permission_version: _Optional[int] = ..., roles_version: _Optional[int] = ..., ttl_ms: _Optional[int] = ...) -> None: ...

class CheckBatchRequest(_message.Message):
    __slots__ = ("user_id", "channel_ids", "need")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    CHANNEL_IDS_FIELD_NUMBER: _ClassVar[int]
    NEED_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    channel_ids: _containers.RepeatedScalarFieldContainer[str]
    need: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, user_id: _Optional[str] = ..., channel_ids: _Optional[_Iterable[str]] = ..., need: _Optional[_Iterable[str]] = ...) -> None: ...

class CheckBatchResponse(_message.Message):
    __slots__ = ("items", "ttl_ms")
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    TTL_MS_FIELD_NUMBER: _ClassVar[int]
    items: _containers.RepeatedCompositeFieldContainer[Decision]
    ttl_ms: int
    def __init__(self, items: _Optional[_Iterable[_Union[Decision, _Mapping]]] = ..., ttl_ms: _Optional[int] = ...) -> None: ...

class CheckUsersRequest(_message.Message):
    __slots__ = ("channel_id", "user_ids", "need")
    CHANNEL_ID_FIELD_NUMBER: _ClassVar[int]
    USER_IDS_FIELD_NUMBER: _ClassVar[int]
    NEED_FIELD_NUMBER: _ClassVar[int]
    channel_id: str
    user_ids: _containers.RepeatedScalarFieldContainer[str]
    need: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, channel_id: _Optional[str] = ..., user_ids: _Optional[_Iterable[str]] = ..., need: _Optional[_Iterable[str]] = ...) -> None: ...

class UserDecision(_message.Message):
    __slots__ = ("user_id", "allowed")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    ALLOWED_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    allowed: bool
    def __init__(self, user_id: _Optional[str] = ..., allowed: _Optional[bool] = ...) -> None: ...

class CheckUsersResponse(_message.Message):
    __slots__ = ("community_id", "items", "ttl_ms")
    COMMUNITY_ID_FIELD_NUMBER: _ClassVar[int]
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    TTL_MS_FIELD_NUMBER: _ClassVar[int]
    community_id: str
    items: _containers.RepeatedCompositeFieldContainer[UserDecision]
    ttl_ms: int
    def __init__(self, community_id: _Optional[str] = ..., items: _Optional[_Iterable[_Union[UserDecision, _Mapping]]] = ..., ttl_ms: _Optional[int] = ...) -> None: ...

class CommunityCheckRequest(_message.Message):
    __slots__ = ("user_id", "community_id", "need")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    COMMUNITY_ID_FIELD_NUMBER: _ClassVar[int]
    NEED_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    community_id: str
    need: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, user_id: _Optional[str] = ..., community_id: _Optional[str] = ..., need: _Optional[_Iterable[str]] = ...) -> None: ...

class CommunityCheckResponse(_message.Message):
    __slots__ = ("allowed", "is_owner", "member_status", "bits", "missing", "policy_version", "ttl_ms")
    ALLOWED_FIELD_NUMBER: _ClassVar[int]
    IS_OWNER_FIELD_NUMBER: _ClassVar[int]
    MEMBER_STATUS_FIELD_NUMBER: _ClassVar[int]
    BITS_FIELD_NUMBER: _ClassVar[int]
    MISSING_FIELD_NUMBER: _ClassVar[int]
    POLICY_VERSION_FIELD_NUMBER: _ClassVar[int]
    TTL_MS_FIELD_NUMBER: _ClassVar[int]
    allowed: bool
    is_owner: bool
    member_status: str
    bits: str
    missing: _containers.RepeatedScalarFieldContainer[str]
    policy_version: int
    ttl_ms: int
    def __init__(self, allowed: _Optional[bool] = ..., is_owner: _Optional[bool] = ..., member_status: _Optional[str] = ..., bits: _Optional[str] = ..., missing: _Optional[_Iterable[str]] = ..., policy_version: _Optional[int] = ..., ttl_ms: _Optional[int] = ...) -> None: ...

class ReadableChannelsRequest(_message.Message):
    __slots__ = ("user_id", "community_id", "need")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    COMMUNITY_ID_FIELD_NUMBER: _ClassVar[int]
    NEED_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    community_id: str
    need: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, user_id: _Optional[str] = ..., community_id: _Optional[str] = ..., need: _Optional[_Iterable[str]] = ...) -> None: ...

class ReadableChannelsResponse(_message.Message):
    __slots__ = ("channel_ids", "policy_version", "ttl_ms", "ai_enabled", "ai_disabled_channel_ids")
    CHANNEL_IDS_FIELD_NUMBER: _ClassVar[int]
    POLICY_VERSION_FIELD_NUMBER: _ClassVar[int]
    TTL_MS_FIELD_NUMBER: _ClassVar[int]
    AI_ENABLED_FIELD_NUMBER: _ClassVar[int]
    AI_DISABLED_CHANNEL_IDS_FIELD_NUMBER: _ClassVar[int]
    channel_ids: _containers.RepeatedScalarFieldContainer[str]
    policy_version: int
    ttl_ms: int
    ai_enabled: bool
    ai_disabled_channel_ids: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, channel_ids: _Optional[_Iterable[str]] = ..., policy_version: _Optional[int] = ..., ttl_ms: _Optional[int] = ..., ai_enabled: _Optional[bool] = ..., ai_disabled_channel_ids: _Optional[_Iterable[str]] = ...) -> None: ...

class ListChannelsRequest(_message.Message):
    __slots__ = ("community_id",)
    COMMUNITY_ID_FIELD_NUMBER: _ClassVar[int]
    community_id: str
    def __init__(self, community_id: _Optional[str] = ...) -> None: ...

class ChannelRef(_message.Message):
    __slots__ = ("id", "state")
    ID_FIELD_NUMBER: _ClassVar[int]
    STATE_FIELD_NUMBER: _ClassVar[int]
    id: str
    state: str
    def __init__(self, id: _Optional[str] = ..., state: _Optional[str] = ...) -> None: ...

class ListChannelsResponse(_message.Message):
    __slots__ = ("community_state", "channels", "ai_enabled", "ai_disabled_channel_ids")
    COMMUNITY_STATE_FIELD_NUMBER: _ClassVar[int]
    CHANNELS_FIELD_NUMBER: _ClassVar[int]
    AI_ENABLED_FIELD_NUMBER: _ClassVar[int]
    AI_DISABLED_CHANNEL_IDS_FIELD_NUMBER: _ClassVar[int]
    community_state: str
    channels: _containers.RepeatedCompositeFieldContainer[ChannelRef]
    ai_enabled: bool
    ai_disabled_channel_ids: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, community_state: _Optional[str] = ..., channels: _Optional[_Iterable[_Union[ChannelRef, _Mapping]]] = ..., ai_enabled: _Optional[bool] = ..., ai_disabled_channel_ids: _Optional[_Iterable[str]] = ...) -> None: ...

class MemberReadableChannelsRequest(_message.Message):
    __slots__ = ("community_id", "need")
    COMMUNITY_ID_FIELD_NUMBER: _ClassVar[int]
    NEED_FIELD_NUMBER: _ClassVar[int]
    community_id: str
    need: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, community_id: _Optional[str] = ..., need: _Optional[_Iterable[str]] = ...) -> None: ...

class MemberReadableChannelsResponse(_message.Message):
    __slots__ = ("channel_ids", "policy_version")
    CHANNEL_IDS_FIELD_NUMBER: _ClassVar[int]
    POLICY_VERSION_FIELD_NUMBER: _ClassVar[int]
    channel_ids: _containers.RepeatedScalarFieldContainer[str]
    policy_version: int
    def __init__(self, channel_ids: _Optional[_Iterable[str]] = ..., policy_version: _Optional[int] = ...) -> None: ...

class ListCommunitiesRequest(_message.Message):
    __slots__ = ("after_id", "limit")
    AFTER_ID_FIELD_NUMBER: _ClassVar[int]
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    after_id: str
    limit: int
    def __init__(self, after_id: _Optional[str] = ..., limit: _Optional[int] = ...) -> None: ...

class ListCommunitiesResponse(_message.Message):
    __slots__ = ("community_ids",)
    COMMUNITY_IDS_FIELD_NUMBER: _ClassVar[int]
    community_ids: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, community_ids: _Optional[_Iterable[str]] = ...) -> None: ...

"""Errors from internal service clients. Authorities fail closed."""


class ClientError(Exception):
    pass


class AuthorityUnavailable(ClientError):
    """The authority (Community, Identity, Messaging) cannot answer now → 503, never allow."""


class NotFound(ClientError):
    pass


class InvalidRequest(ClientError):
    pass

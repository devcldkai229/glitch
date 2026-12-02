"""Provider error taxonomy. Callers branch on these, never on SDK exceptions."""


class ProviderError(Exception):
    """Base class. `retryable` errors may fall through to the next model in a chain."""

    retryable: bool = False


class ProviderUnavailable(ProviderError):
    """Network failure, 5xx, or the provider process is down."""

    retryable = True


class ProviderTimeout(ProviderError):
    retryable = True


class ProviderRateLimited(ProviderError):
    retryable = True


class ProviderBusy(ProviderError):
    """Local concurrency gate full: shed load instead of queueing unboundedly."""

    retryable = True


class CircuitOpen(ProviderError):
    retryable = True


class ProviderBadResponse(ProviderError):
    """The provider answered but the payload is unusable (bad JSON, schema miss)."""


class ProviderConfigError(ProviderError):
    """Configuration is invalid (unknown provider, unsupported capability, paid provider locked)."""

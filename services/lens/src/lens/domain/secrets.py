"""Secret detection for content Lens indexes from a repository (AI-9, review P2).

File names are filtered first (sync `wanted()`); this module looks at the
text itself, because a credential committed into `config/prod.yaml` or a
workflow file would otherwise reach every channel reader through Ask.

- High-confidence credential formats (cloud keys, provider tokens, private
  key blocks, JWTs) make the whole file skip: what is next to a real key is
  usually more of the same.
- Generic `password = ...` / `api_key: ...` assignments and credentials in
  connection URLs are redacted in place. References (`${VAR}`, `<placeholder>`,
  `os.environ[...]`) are left alone.

Pure functions, no I/O.
"""

from __future__ import annotations

import re

REDACTED = "[REDACTED]"

_HIGH_CONFIDENCE = re.compile(
    r"(?:"
    r"\b(?:AKIA|ASIA|AGPA|AIDA|AROA)[0-9A-Z]{16}\b"  # AWS access key id
    r"|\bgh[pousr]_[A-Za-z0-9]{36,}\b"  # GitHub tokens
    r"|\bgithub_pat_[A-Za-z0-9_]{22,}\b"
    r"|\bglpat-[A-Za-z0-9_-]{20,}\b"  # GitLab
    r"|\bxox[abposr]-[A-Za-z0-9-]{10,}\b"  # Slack
    r"|\b[sr]k_live_[0-9A-Za-z]{16,}\b"  # Stripe live keys
    r"|\bAIza[0-9A-Za-z_-]{35}\b"  # Google API key
    r"|\bsk-(?:proj-|ant-)?[A-Za-z0-9_-]{32,}\b"  # OpenAI / Anthropic style keys
    r"|-----BEGIN (?:RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?-----"
    r"|\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b"  # JWT
    r'|"private_key"\s*:\s*"-----BEGIN'  # service-account JSON
    r")"
)

# key = value / key: value where the key names a secret and the value is a literal.
_ASSIGNMENT = re.compile(
    r"(?i)(?P<key>\b[\w.-]*(?:password|passwd|pwd|secret|api[_-]?key|access[_-]?key|auth[_-]?token|"
    r"access[_-]?token|refresh[_-]?token|client[_-]?secret|private[_-]?key|webhook[_-]?secret|dsn)[\w.-]*"
    r"[\"']?\s*[:=]\s*[\"']?)"
    r"(?P<value>(?![$<{%]|os\.|process\.|env\(|getenv|none\b|null\b|true\b|false\b|changeme\b|example\b|"
    r"redacted\b|xxx|\*\*\*)[^\s\"'`,;}{]{8,})"
)

# scheme://user:password@host (password is not a placeholder).
_URL_CREDENTIALS = re.compile(r"(?P<head>\b[a-z][a-z0-9+.-]*://[^/\s:@\"']+:)(?P<value>[^/\s@\"'<>${}]{3,})(?=@)")


def has_hard_secret(text: str) -> bool:
    """True when the text holds a credential in a known high-confidence format."""
    return _HIGH_CONFIDENCE.search(text) is not None


def redact(text: str) -> tuple[str, int]:
    """Redact generic secret assignments and URL credentials. Returns (text, count)."""
    out, n1 = _ASSIGNMENT.subn(lambda m: m.group("key") + REDACTED, text)
    out, n2 = _URL_CREDENTIALS.subn(lambda m: m.group("head") + REDACTED, out)
    return out, n1 + n2

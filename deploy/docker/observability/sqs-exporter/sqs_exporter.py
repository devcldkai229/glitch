"""Read-only Prometheus exporter of LocalStack SQS queue depth (GL-ADR-061).

LocalStack has no metrics endpoint, so a queue whose consumer is down, or a
DLQ that fills up, was invisible except through the services' own errors.
On every scrape this lists the queues and reads their approximate counts:

  sqs_queue_messages{queue="glitch-local-community", kind="main"|"dlq",
                     state="visible"|"inflight"|"delayed"}
  sqs_exporter_queue_count, sqs_exporter_up (1 if LocalStack answered)

Only ListQueues and GetQueueAttributes are called (never receive, delete or
purge). Labels are bounded: queue names come from the bootstrap list. The
endpoint must be LocalStack; real AWS is refused (no credentials are used).
Standard library only, so the container is a stock python image.
"""

from __future__ import annotations

import os
import sys
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ENDPOINT = os.environ.get("SQS_ENDPOINT", "http://localstack:4566").rstrip("/")
REGION = os.environ.get("AWS_REGION", "ap-southeast-1")
PORT = int(os.environ.get("PORT", "9434"))
TIMEOUT_S = 5
NS = {"q": "http://queue.amazonaws.com/doc/2012-11-05/"}
LOCAL_HOSTS = {"localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal"}
STATES = {
    "ApproximateNumberOfMessages": "visible",
    "ApproximateNumberOfMessagesNotVisible": "inflight",
    "ApproximateNumberOfMessagesDelayed": "delayed",
}


def _check_endpoint(raw: str) -> None:
    host = (urllib.parse.urlsplit(raw).hostname or "").lower()
    if host not in LOCAL_HOSTS:
        sys.exit(f"sqs-exporter: endpoint host {host!r} is not LocalStack; refusing")


def _call(path: str, params: dict[str, str]) -> ET.Element:
    query = urllib.parse.urlencode({**params, "Version": "2012-11-05"})
    req = urllib.request.Request(f"{ENDPOINT}{path}?{query}")
    # LocalStack takes the region from the credential scope; nothing is signed.
    req.add_header(
        "Authorization",
        f"AWS4-HMAC-SHA256 Credential=local/20260101/{REGION}/sqs/aws4_request, SignedHeaders=host, Signature=0",
    )
    with urllib.request.urlopen(req, timeout=TIMEOUT_S) as res:  # noqa: S310 - LocalStack endpoint, checked
        return ET.fromstring(res.read())


def collect() -> str:
    lines = [
        "# HELP sqs_queue_messages Approximate messages in a LocalStack SQS queue.",
        "# TYPE sqs_queue_messages gauge",
    ]
    try:
        root = _call("/", {"Action": "ListQueues"})
        paths = sorted(urllib.parse.urlsplit(e.text or "").path for e in root.iterfind(".//q:QueueUrl", NS))
        for path in paths:
            name = path.rsplit("/", 1)[-1]
            kind = "dlq" if name.endswith("-dlq") else "main"
            base = name.removesuffix("-dlq")
            params = {"Action": "GetQueueAttributes"}
            for i, attr in enumerate(STATES, 1):
                params[f"AttributeName.{i}"] = attr
            attrs = _call(path, params)
            for a in attrs.iterfind(".//q:Attribute", NS):
                state = STATES.get(a.findtext("q:Name", "", NS))
                if state:
                    value = int(a.findtext("q:Value", "0", NS) or 0)
                    lines.append(f'sqs_queue_messages{{queue="{base}",kind="{kind}",state="{state}"}} {value}')
        up, count = 1, len(paths)
    except Exception as exc:  # noqa: BLE001 - any failure is "LocalStack did not answer"
        print(f"sqs-exporter: scrape failed: {type(exc).__name__}", file=sys.stderr, flush=True)
        up, count = 0, 0
    lines += [
        "# HELP sqs_exporter_up 1 if LocalStack answered the last scrape.",
        "# TYPE sqs_exporter_up gauge",
        f"sqs_exporter_up {up}",
        "# HELP sqs_exporter_queue_count Queues seen in the last scrape.",
        "# TYPE sqs_exporter_queue_count gauge",
        f"sqs_exporter_queue_count {count}",
    ]
    return "\n".join(lines) + "\n"


class Handler(BaseHTTPRequestHandler):
    def do_GET(self) -> None:  # noqa: N802 - http.server API
        if self.path != "/metrics":
            self.send_error(404)
            return
        body = collect().encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/plain; version=0.0.4")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args: object) -> None:  # quiet: one line per scrape is noise
        return


if __name__ == "__main__":
    _check_endpoint(ENDPOINT)
    if "--once" in sys.argv:
        sys.stdout.write(collect())
        sys.exit(0)
    print(f"sqs-exporter: {ENDPOINT} region {REGION} on :{PORT}", flush=True)
    ThreadingHTTPServer(("0.0.0.0", PORT), Handler).serve_forever()  # noqa: S104 - container port, not published

"""Snapshot of the LocalStack S3 buckets, run INSIDE the glitch-localstack
container (it has python3 + boto3). LocalStack community keeps no S3 objects
across restarts; this keeps them on the host.

  backup  <dir> [bucket...]   read every object (GET only) into <dir>/<bucket>/
                              plus <dir>/<bucket>.manifest.jsonl (content type,
                              cache control, metadata) — the bytes alone would
                              lose how the object is served.
  restore <dir> [bucket...]   put back each object of the snapshot that is
                              missing now (HEAD first), with its content type,
                              cache control and metadata. Existing objects are
                              never overwritten; buckets are not created (the
                              LocalStack bootstrap owns them).

Driven by tools/s3-backup.ps1 and tools/s3-restore.ps1. Local LocalStack only:
the endpoint is fixed to the container's own localhost:4566.
"""

import json
import os
import sys

import boto3
from botocore.config import Config
from botocore.exceptions import ClientError

ENDPOINT = "http://localhost:4566"


def client():
    # LocalStack accepts any key pair; these are its documented dummy values.
    return boto3.client(
        "s3",
        endpoint_url=ENDPOINT,
        region_name=os.environ.get("AWS_DEFAULT_REGION", "ap-southeast-1"),
        aws_access_key_id="test",
        aws_secret_access_key="test",
        config=Config(s3={"addressing_style": "path"}, retries={"max_attempts": 3}),
    )


def safe_path(root, bucket, key):
    path = os.path.normpath(os.path.join(root, bucket, key))
    if not path.startswith(os.path.normpath(os.path.join(root, bucket)) + os.sep):
        raise ValueError(f"unsafe key {key!r}")
    return path


def backup(s3, root, buckets):
    for bucket in buckets:
        n = size = 0
        manifest = os.path.join(root, f"{bucket}.manifest.jsonl")
        os.makedirs(os.path.join(root, bucket), exist_ok=True)
        with open(manifest, "w", encoding="utf-8") as out:
            for page in s3.get_paginator("list_objects_v2").paginate(Bucket=bucket):
                for obj in page.get("Contents", []):
                    key = obj["Key"]
                    path = safe_path(root, bucket, key)
                    os.makedirs(os.path.dirname(path), exist_ok=True)
                    res = s3.get_object(Bucket=bucket, Key=key)
                    with open(path, "wb") as f:
                        for chunk in res["Body"].iter_chunks(1 << 20):
                            f.write(chunk)
                    out.write(json.dumps({
                        "key": key,
                        "size": obj["Size"],
                        "content_type": res.get("ContentType"),
                        "cache_control": res.get("CacheControl"),
                        "content_disposition": res.get("ContentDisposition"),
                        "metadata": res.get("Metadata") or {},
                    }) + "\n")
                    n += 1
                    size += obj["Size"]
        print(f"[backup] {bucket}: {n} objects, {size / 1048576:.1f} MiB", flush=True)


def restore(s3, root, buckets):
    for bucket in buckets:
        manifest = os.path.join(root, f"{bucket}.manifest.jsonl")
        if not os.path.exists(manifest):
            print(f"[restore] {bucket}: no snapshot, skipped", flush=True)
            continue
        put = kept = missing = 0
        with open(manifest, encoding="utf-8") as f:
            for line in f:
                item = json.loads(line)
                key = item["key"]
                try:
                    s3.head_object(Bucket=bucket, Key=key)
                    kept += 1
                    continue
                except ClientError as e:
                    if e.response.get("Error", {}).get("Code") not in ("404", "NoSuchKey", "NotFound"):
                        raise
                path = safe_path(root, bucket, key)
                if not os.path.exists(path):
                    missing += 1
                    continue
                extra = {"Metadata": item.get("metadata") or {}}
                for field, arg in (("content_type", "ContentType"), ("cache_control", "CacheControl"), ("content_disposition", "ContentDisposition")):
                    if item.get(field):
                        extra[arg] = item[field]
                with open(path, "rb") as body:
                    s3.put_object(Bucket=bucket, Key=key, Body=body, **extra)
                put += 1
        print(f"[restore] {bucket}: {put} restored, {kept} already there, {missing} missing from the snapshot", flush=True)


def main():
    if len(sys.argv) < 3 or sys.argv[1] not in ("backup", "restore"):
        sys.exit(__doc__)
    mode, root, wanted = sys.argv[1], sys.argv[2], sys.argv[3:]
    s3 = client()
    buckets = wanted or [b["Name"] for b in s3.list_buckets().get("Buckets", [])]
    (backup if mode == "backup" else restore)(s3, root, buckets)


if __name__ == "__main__":
    main()

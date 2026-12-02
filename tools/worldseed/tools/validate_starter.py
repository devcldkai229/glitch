#!/usr/bin/env python3
"""Validate starter corpus and config only; no network or DB operations."""

import argparse
import collections
import hashlib
import json
import pathlib
import unicodedata

ROOT = pathlib.Path(__file__).resolve().parents[1]


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def iter_jsonl(path):
    with path.open(encoding="utf-8") as f:
        for n, line in enumerate(f, 1):
            if line.strip():
                yield n, json.loads(line)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--report", type=pathlib.Path)
    args = ap.parse_args()
    errors = []
    cat = read_json(ROOT / "corpus/topics/catalog.json")["topics"]
    keys = {x["topic_key_proposed"] for x in cat}
    if len(cat) != 49 or len(keys) != 49:
        errors.append("Expected 49 unique proposed topics")
    concepts = {}
    seen_names = set()
    coverage = collections.defaultdict(set)
    for n, c in iter_jsonl(ROOT / "corpus/community_concepts.jsonl"):
        cid = c["concept_id"]
        name = c["name"].casefold()
        if cid in concepts or name in seen_names:
            errors.append(f"duplicate concept at line {n}")
        if c["topic_key_proposed"] not in keys:
            errors.append(f"unknown concept topic {cid}")
        concepts[cid] = c
        seen_names.add(name)
    sessions = set()
    fingerprints = set()
    counts = collections.Counter()
    turns = 0
    lengths = collections.Counter()
    reviews = collections.Counter()
    files = []
    for f in sorted((ROOT / "corpus/conversations").glob("*.jsonl")):
        for n, s in iter_jsonl(f):
            sid = s["session_id"]
            k = s["topic_key_proposed"]
            lang = s["language"]
            slots = set(s["speaker_slots"])
            cid = s["community_concept_id"]
            if sid in sessions:
                errors.append(f"duplicate session {sid}")
            sessions.add(sid)
            counts[lang] += 1
            reviews[s["review_status"]] += 1
            coverage[k].add(lang)
            if k not in keys:
                errors.append(f"{sid}: unknown topic")
            if cid is not None and (cid not in concepts or concepts[cid]["topic_key_proposed"] != k):
                errors.append(f"{sid}: bad concept reference")
            if len(s["turns"]) < 2 or len(slots) < 2:
                errors.append(f"{sid}: insufficient dialogue")
            if s["turns"][0]["delay_seconds"] != 0:
                errors.append(f"{sid}: first turn delay not zero")
            bodies = []
            used = set()
            for t in s["turns"]:
                b = t["body"]
                turns += 1
                bodies.append(b)
                used.add(t["speaker"])
                if t["speaker"] not in slots or not b.strip() or len(b) > 4000 or t["delay_seconds"] < 0:
                    errors.append(f"{sid}: invalid turn")
                if b != unicodedata.normalize("NFC", b):
                    errors.append(f"{sid}: non-NFC ordinary text")
                lengths["under_80" if len(b) < 80 else "80_to_600" if len(b) <= 600 else "over_600"] += 1
            if len(used) < 2:
                errors.append(f"{sid}: single speaker")
            fp = hashlib.sha256("\n".join(bodies).casefold().encode()).hexdigest()
            if fp in fingerprints:
                errors.append(f"{sid}: exact repeated conversation")
            fingerprints.add(fp)
        files.append({"path": str(f.relative_to(ROOT)), "sha256": hashlib.sha256(f.read_bytes()).hexdigest()})
    for k in keys:
        if not {"vi", "en"} <= coverage[k]:
            errors.append(f"{k}: missing VI/EN pilot")
    dist = read_json(ROOT / "configs/distributions.json")
    m = read_json(ROOT / "configs/m.json")["targets"]
    for k, v in dist.items():
        if k.endswith("_pct") and sum(v.values()) != 100:
            errors.append(f"{k}: percentages !=100")
    for k in ["community_size_counts_M", "topic_community_primary_counts_M"]:
        if sum(dist[k].values()) != m["communities"]:
            errors.append(f"{k}: count mismatch")
    report = {
        "status": "PASS" if not errors else "FAIL",
        "scope": "starter structural checks only; no human naturalness, operational schema, ACL or load validation",
        "topics": len(keys),
        "community_concepts": len(concepts),
        "sessions": len(sessions),
        "turns": turns,
        "language_session_counts": dict(counts),
        "message_length_counts": dict(lengths),
        "review_status_counts": dict(reviews),
        "exact_conversation_duplicates": len(sessions) - len(fingerprints),
        "files": files,
        "errors": errors,
    }
    print(json.dumps(report, ensure_ascii=False, indent=2))
    if args.report:
        args.report.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf8")
    return bool(errors)


if __name__ == "__main__":
    raise SystemExit(main())

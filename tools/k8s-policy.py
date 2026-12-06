"""Policy checks on the rendered GLITCH Helm chart (GL-ADR-005 "policy checks").

    helm template glitch platform/kubernetes/charts/glitch > rendered.yaml
    uv run --frozen python tools/k8s-policy.py rendered.yaml

Fails (exit 1) when a workload could run as root, write its root filesystem,
keep Linux capabilities, mount a service-account token, run without limits,
when an API unit has no probes, when a Secret is rendered into the chart, or
when an HTTPRoute serves /<svc>/internal without the edge deny (DRIFT-15).
"""

from __future__ import annotations

import sys
from typing import Any

import yaml


def pod_spec(doc: dict[str, Any]) -> dict[str, Any] | None:
    kind = doc.get("kind")
    if kind in ("Deployment", "StatefulSet", "DaemonSet", "Job"):
        spec: dict[str, Any] = doc["spec"]["template"]["spec"]
        return spec
    return None


def check(docs: list[dict[str, Any]]) -> list[str]:
    problems: list[str] = []
    workloads = 0
    for doc in docs:
        kind, name = doc.get("kind"), doc.get("metadata", {}).get("name")
        where = f"{kind}/{name}"
        if kind == "Secret":
            problems.append(f"{where}: Secrets are created by the operator, never rendered by the chart")
        spec = pod_spec(doc)
        if spec is not None:
            workloads += 1
            if spec.get("automountServiceAccountToken") is not False:
                problems.append(f"{where}: automountServiceAccountToken must be false")
            psc = spec.get("securityContext") or {}
            if psc.get("runAsNonRoot") is not True:
                problems.append(f"{where}: runAsNonRoot must be true")
            if (psc.get("seccompProfile") or {}).get("type") != "RuntimeDefault":
                problems.append(f"{where}: seccompProfile RuntimeDefault required")
            for c in spec.get("containers", []):
                cw = f"{where} container {c.get('name')}"
                sc = c.get("securityContext") or {}
                if sc.get("allowPrivilegeEscalation") is not False:
                    problems.append(f"{cw}: allowPrivilegeEscalation must be false")
                if sc.get("readOnlyRootFilesystem") is not True:
                    problems.append(f"{cw}: readOnlyRootFilesystem must be true")
                if (sc.get("capabilities") or {}).get("drop") != ["ALL"]:
                    problems.append(f"{cw}: capabilities must drop ALL")
                limits = (c.get("resources") or {}).get("limits") or {}
                if not limits.get("cpu") or not limits.get("memory"):
                    problems.append(f"{cw}: cpu and memory limits required")
                image = str(c.get("image", ""))
                if image.endswith(":latest") or ":" not in image.rsplit("/", 1)[-1]:
                    problems.append(f"{cw}: image must carry an explicit tag ({image})")
                labels = doc.get("metadata", {}).get("labels", {})
                is_api = kind == "Deployment" and labels.get("app.kubernetes.io/component") == "api"
                if is_api and (not c.get("readinessProbe") or not c.get("livenessProbe")):
                    problems.append(f"{cw}: api units need readiness and liveness probes")
        if kind == "HTTPRoute":
            for rule in doc["spec"].get("rules", []):
                for m in rule.get("matches", []):
                    value = str((m.get("path") or {}).get("value", ""))
                    if value.endswith("/internal"):
                        names = [
                            (f.get("extensionRef") or {}).get("name")
                            for f in rule.get("filters", [])
                            if f.get("type") == "ExtensionRef"
                        ]
                        if "glitch-deny-edge" not in names:
                            problems.append(f"{where}: {value} must be denied at the edge (DRIFT-15)")
    if workloads == 0:
        problems.append("no workloads rendered")
    return problems


def main(path: str) -> int:
    with open(path, encoding="utf-8") as f:
        docs = [d for d in yaml.safe_load_all(f) if isinstance(d, dict)]
    problems = check(docs)
    for p in problems:
        print(f"[policy] {p}", file=sys.stderr)
    if problems:
        print(f"\n{len(problems)} policy violation(s)", file=sys.stderr)
        return 1
    kinds: dict[str, int] = {}
    for d in docs:
        kinds[str(d.get("kind"))] = kinds.get(str(d.get("kind")), 0) + 1
    print("k8s policy ok: " + ", ".join(f"{v} {k}" for k, v in sorted(kinds.items())))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1]))

# GLITCH Kubernetes lab (GL-ADR-004/005)

Status: **IMPLEMENTED (lab chart), 2026-12-06.** It is rendered and policy-checked in CI (`kubernetes-lab` job). It has **not** been installed on a cluster by CI or by an agent. Only a local kind/k3d cluster is in scope; nothing here creates cloud resources (GL-ADR-006).

## What the chart deploys

`charts/glitch` covers the 8 Go services that have an image: `gateway-auth`, `identity`, `community`, `messaging`, `realtime`, `notification`, `subscription` and `payment`.

| Object | Per service |
|---|---|
| Deployment `<svc>` | The API (`/app/api`), with readiness and liveness probes on `/health/live` |
| Deployment `<svc>-<worker>` | Each worker from `tools/services.ps1` (outbox relays, sweeps), same image |
| Service `<svc>` | ClusterIP on the Compose port. Cluster DNS names match Compose names, so `http://identity:8081` works unchanged |
| Job `<svc>-migrate` | `goose up` as a pre-install/pre-upgrade hook. Forward only; there is no down |
| HTTPRoute `<svc>` | Mirrors `deploy/gateway/dynamic/routes.yml`: `/<svc>/internal` is denied, `routes.public` has no ForwardAuth, and the rest of `/<svc>` goes through ForwardAuth and a per-token rate limit |

Shared objects:

- One `Gateway` on the Traefik GatewayClass.
- Traefik `Middleware`s: ForwardAuth to `gateway-auth`, the edge deny, the rate limits, and a strip-prefix per service.
- NetworkPolicies. Ingress is denied by default. GLITCH pods may call each other, and the Traefik namespace may reach the API units.

Hardening applies to every pod (enforced by `tools/k8s-policy.py`):

- non-root (UID 65532), `RuntimeDefault` seccomp;
- read-only root filesystem, with `/tmp` as an `emptyDir`;
- all capabilities dropped, no privilege escalation;
- no service-account token;
- CPU and memory limits.

The chart **never renders a Secret**.

## Not in the chart (and why)

| Missing | Reason |
|---|---|
| Postgres, Redis, LocalStack SNS/SQS | These are stateful dependencies. Run them with Compose on the host, or with your own releases, and point the Secrets at them |
| `media`, `cosmetics`, `publishing`, `broadcast`, `commerce`, the Python AI services, `apps/web` | They have no Dockerfile yet. Add one before adding them to `values.yaml` |
| Realtime live lane (`cmd/live`, `live.localhost`) | It is deployed as a worker but not routed. It needs its own host listener |
| Prometheus scraping | `obs.ServeMetrics` binds `127.0.0.1`. A pod-IP metrics bind is a separate change |
| Argo CD | GL-ADR-P09 (Helm CLI first or Argo CD) is still Open |

## Run it on kind (owner, local only, no cost)

Prerequisites:

- `kind`, `helm` and `kubectl`.
- Traefik installed with its Gateway API provider and CRDs, for example the Traefik Helm chart with `providers.kubernetesGateway.enabled=true`.
- The Gateway API standard CRDs.

1. **Build the images** from the repository root and load them into kind:

   ```powershell
   foreach ($s in "gateway-auth","identity","community","messaging","realtime","notification","subscription","payment") {
     docker build -f "services/$s/Dockerfile" -t "glitch/${s}:dev" .
     kind load docker-image "glitch/${s}:dev"
   }
   ```

2. **Create one Secret per service** from its local env file. Kubernetes stores the file; the chart only references `<svc>-env`.
   - Hosts in that file must be reachable from pods, for example `host.docker.internal` instead of `127.0.0.1`.
   - Migrating services also need `MIGRATION_DATABASE_URL` in it.

   ```powershell
   kubectl create namespace glitch
   foreach ($s in "gateway-auth","identity","community","messaging","realtime","notification","subscription","payment") {
     kubectl -n glitch create secret generic "$s-env" --from-env-file="services/$s/.env"
   }
   ```

3. **Install the chart:**

   ```powershell
   helm upgrade --install glitch platform/kubernetes/charts/glitch -n glitch
   ```

4. **Smoke test:**

   ```powershell
   curl -H "Host: api.glitch.lab" http://localhost:<traefik-web-port>/identity/health/live
   ```

   Expect `200`. Then call `/identity/internal/...` and expect `403`.

Remove the lab with `helm uninstall glitch -n glitch` and `kind delete cluster`. Both are local only.

## Verify (what CI runs)

```bash
helm lint --strict platform/kubernetes/charts/glitch
helm template glitch platform/kubernetes/charts/glitch -n glitch > /tmp/glitch.yaml
uv run --frozen python tools/k8s-policy.py /tmp/glitch.yaml
```

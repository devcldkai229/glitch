# libs/go/platform — shared Go platform module (GL-ADR-050)

One module for the cross-cutting code every Go service needs, instead of
copies kept in sync by a script. Today: `obs` (logs, traces, metrics,
circuit breakers — GL-ADR-049).

Services use it with a local replace (no registry, no tags):

```
require github.com/devcldkai229/glitch/libs/go/platform v0.0.0
replace github.com/devcldkai229/glitch/libs/go/platform => ../../libs/go/platform
```

- `go 1.26.0` with `toolchain go1.26.12` (Go 1.25 is out of support; govulncheck in CI
  fails on a called vulnerability). Services pin the same toolchain.
- Docker images build from the repository root so the replace resolves
  (`docker build -f services/<svc>/Dockerfile .`).
- Nx: every Go service lists `go-platform` in `implicitDependencies`, so a
  change here re-runs their CI.
- Only domain-free code belongs here (no service's types, schemas or
  business rules); bounded contexts still never share their internals.

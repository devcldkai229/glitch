# GLITCH customization of Anton Babenko terraform-skill 1.17.1

- Upstream: https://github.com/antonbabenko/terraform-skill/tree/master/skills/terraform-skill
- Source: user-supplied `terraform-skill.rar` containing `SKILL.md` and eight reference markdown files.
- License: Apache License 2.0; upstream authorship and original reference materials retained. See `LICENSE` and upstream repository for attribution. The GLITCH-specific additions are local customizations, not official upstream recommendations.
- Edited upstream `SKILL.md` by inserting a mandatory GLITCH guardrail section before generic Response Contract; preserved original main guidance below it.
- Edited `references/ci-cd-workflows.md`: replaced generic GitHub and GitLab sample pipelines with non-deploying PR-only skeletons (no remote plan, paid tests, or apply); added GLITCH warning and real `terraform test` caveat.
- Edited `references/testing-frameworks.md` and `references/state-management.md` to add prominent non-mutating-by-default notes.
- Preserved other original reference files (module patterns, security/compliance, code patterns, LSP, quick reference) unmodified.
- Added five GLITCH-specific reference files and an evaluation prompt set. Added one Cursor global `.mdc` cost gate under repository rules.
- Core decisions: Go independent microservices, Community owns channel RBAC; PostgreSQL+ELK, Traefik; Helm/K8s optional EKS; NO automatic AWS apply/destroy; pricing and approval before billable operations.
- Documented references need CURRENT provider/runtime/region verification. This package does not provision or verify any AWS resources.

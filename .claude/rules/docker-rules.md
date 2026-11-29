# Docker Rules (PART 26)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO

- Never place the production Dockerfile or compose files at the repository root.
- Never bake secrets, mutable runtime data, or CI-only files into the image.
- Do not set a Dockerfile `USER` or create the runtime account in the Dockerfile. The container starts as root so the entrypoint can prepare ownership and permissions; the application then drops to its dedicated account after privileged initialization.

## CRITICAL - ALWAYS DO

- Keep Docker definitions under `docker/` and use the required multi-stage build and rootfs overlay.
- Apply OCI metadata, permissions, tini/entrypoint, health checks, and runtime user as specified.
- Use the prescribed network, port binding, volume, logging, and compose profile conventions.

## Key rules

- Release and development images remain distinct; build-only tools do not ship in runtime layers.
- Documentation-only branch events do not trigger image workflows; tag, scheduled, and manual triggers follow PART 27.
- `.dockerignore` excludes build/CI/runtime artifacts while retaining modules and required Docker assets.

## KEY DECISIONS (pre-answered)

| Question | Answer | Spec Reference |
|----------|--------|----------------|
| Runtime image? | Build and runtime stages are separate; runtime artifacts follow PART 26. | PART 26. |

## TERMINOLOGY

| Term | Meaning |
|------|---------|
| Specification | The current requirements in AI.md. |
| Product behavior | The requirements in IDEA.md. |

## QUICK REFERENCE

Keep Docker assets in docker/ and follow the specified rootfs, entrypoint, and health check.

For complete details, see AI.md PART 26.

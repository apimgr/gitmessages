# Makefile Rules (PART 25)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO

- Never compile Go on the host or install a host Go toolchain as a workaround.
- Never use Make targets from CI workflows where AI.md requires explicit commands.
- Never let cleanup delete user data or runtime directories not created by the target.

## CRITICAL - ALWAYS DO

- Provide exactly the six PART 25 targets: `build`, `test`, `release`, `docker`, `clean`, and default `help`; do not add a standalone lint target.
- Run Go targets in `casjaysdev/go:latest` with `CGO_ENABLED=0` and the prescribed cache mounts.
- Derive project variables from IDEA.md, the Git remote, then the documented path fallback.

## Key rules

- Keep targets bounded, reproducible, and safe; document variables and target behavior in `make help`.
- Release checksum manifests cover every other staged release asset and exclude both checksum files themselves.
- Preserve the distinction between local Makefile workflows and provider-native CI.

## KEY DECISIONS (pre-answered)

| Question | Answer | Spec Reference |
|----------|--------|----------------|
| Local build? | The Makefile has exactly six targets and is not used by CI. | PART 25. |

## TERMINOLOGY

| Term | Meaning |
|------|---------|
| Specification | The current requirements in AI.md. |
| Product behavior | The requirements in IDEA.md. |

## QUICK REFERENCE

Run Go targets in casjaysdev/go:latest and preserve the cleanup boundary.

For complete details, see AI.md PART 25.

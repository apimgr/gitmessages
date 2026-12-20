# Configuration Rules (PART 5, 6, 12)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO

- Never store operator secrets in ordinary configuration, drop-ins, source code, or logs.
- Never silently accept invalid configuration values or let empty values accidentally override defaults.
- Never enable debug mode implicitly from development mode or deployment environment.

## CRITICAL - ALWAYS DO

- Use the canonical top-level configuration sections; `server.*` is reserved for process identity and listener settings.
- Validate values at load time, report invalid values safely, and apply documented defaults.
- Preserve the precedence and restart/live-reload rules defined in AI.md.

## Key rules

- Keep secrets in `secrets.yml`; ordinary settings belong in `server.yml` or their documented `server.d/` drop-in.
- Mode and debug flag are independent; explicit flags and environment values follow the specified precedence.
- Config changes must be atomic, validated, and safely reloaded according to the setting's contract.
- The built-in daily maintenance task runs at 00:00 UTC regardless of the scheduler's configured timezone.

## KEY DECISIONS (pre-answered)

| Question | Answer | Spec Reference |
|----------|--------|----------------|
| Configuration? | Configuration files are the sole source of configuration; secrets remain separate. | PART 5, 6, 12. |

## TERMINOLOGY

| Term | Meaning |
|------|---------|
| Specification | The current requirements in AI.md. |
| Product behavior | The requirements in IDEA.md. |

## QUICK REFERENCE

Validate canonical settings, preserve precedence, and apply the documented reload behavior.

For complete details, see AI.md PART 5, 6, 12.

# Part 5 configuration migration

- [ ] Complete the Part 5 legacy-key migration for `server.yml` and each `server.d/` drop-in. Implement key-specific aliases, removals, conflict handling, scheduler task migration, and encrypted DNS credential migration while preserving source files and the specified read-only fallback behavior.
- [ ] Make application-generated configuration writes update the file that supplies each key (or `server.yml` when only a built-in default supplies it); do not create or write `server.d/` drop-ins automatically.

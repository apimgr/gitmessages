# Development

The source is organized under `src/`. Curated catalog data lives in `src/messages/data/` and is embedded into the binaries. The `src/web/` package serves the SSR site, REST API, OpenAPI/PWA routes, and the pinned browser assets under `src/web/static/vendor/` and startup scripts under `src/web/static/js/`. `src/swagger/` builds OpenAPI output and supplies its theme; `src/graphql/` contains the GraphQL handler, schema, resolvers, and GraphiQL theme. `src/client/` contains the companion CLI.

The catalog is authored for this project or explicitly released for inclusion in its releases. Catalog changes are reviewed and shipped with the application; the service does not ingest messages from external content providers.

Use Docker-backed Make targets; do not install or invoke Go directly on the host:

```sh
make build
make test
```

The CI lint gate runs `go vet` and `staticcheck` in the same Go toolchain container. To run it locally:

```sh
docker run --rm --name "gitmessages-$(od -An -N4 -tx4 /dev/urandom | tr -d '[:space:]')" --no-healthcheck -v "$PWD:/app" -w /app casjaysdev/go:latest sh -c 'go vet ./... && staticcheck ./...'
```

OpenAPI supersets for all supported locales are generated from the route definitions in `src/web` into `src/swagger/assets/openapi-*.json`. The `make` build and test targets run `go generate ./src/swagger`; do not edit generated documents by hand.

Run `bash scripts/verify-licenses.sh` inside `casjaysdev/go:latest` to check dependency license metadata and compatibility. Dependencies that the scanner cannot identify must have a reviewed entry in `.github/license-overrides.txt` (`module SPDX-ID reviewer date evidence`); unused overrides are rejected. The script prints the resolved license report and removes its temporary report and license files on exit; third-party attributions are maintained in `LICENSE.md`.

## Binary integration checks

The `make build` target produces debug binaries for all supported platforms in `$PROJECT_TMP_DIR/go/bin/`; `make release` writes production binaries and release metadata to `$PROJECT_TMP_DIR/go/release/`. The `make test` target runs static analysis, vulnerability scanning, unit tests with coverage, and the basic binary checks. Phase 2 checks are manual and run compiled binaries inside isolated containers. They build from a temporary source copy and clean up their containers and temporary files on exit; E2E preserves redacted failure artifacts in a project-scoped temporary directory.

```sh
./tests/run_tests.sh
./tests/docker.sh
./tests/incus.sh [systemd|openrc|all]
./tests/e2e.sh
```

`run_tests.sh` runs the basic Docker checks and exits with status 69 when Docker is unavailable; there is no Incus fallback because the Incus runner also needs Docker to build its test binaries. `docker.sh` validates both binaries and exercises the server routes and CLI in Alpine. `incus.sh` checks service behavior under systemd and OpenRC; it runs both modes by default. The separate `e2e.sh` suite runs the browser tests through an isolated Docker network with a Chromium sidecar. It covers server-rendered, no-JavaScript, and full-browser behavior. E2E is on demand for beta testing and is not part of the commit gate.

When changing catalog fields or API behavior, keep the REST API, GraphQL schema, OpenAPI output, browser pages, CLI output, and this documentation aligned. Add tests for behavior changes and maintain the CI coverage threshold.

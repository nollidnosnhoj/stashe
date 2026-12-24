# Stashe contributor guide

Stashe is a shared snippet library for trusted homelabs and tailnets. It has no application login. Keep browser assets local, keep unsaved snippets in the browser, and treat snippet text as untrusted input.

## Development

Run commands from the repository root. Review `mise.toml`, then run `mise trust` and `mise install` on a new checkout.

- `mise run dev` starts Air with automatic browser refresh at `http://127.0.0.1:8080`. Set `ADDR` to change the address and `DB_PATH` to use a database other than `./stashe.db`.
- `mise run test` regenerates stale assets and queries, then runs `go test ./...`.
- `mise run build` produces the self-contained `./stashe` executable with CGO disabled.

## Where to make changes

| Area | Source | Regenerate |
| --- | --- | --- |
| HTTP handlers, validation, startup, Chroma highlighting | `main.go` | — |
| Server-rendered UI | `view.templ` | `mise run assets` |
| Tailwind and editor styles | `styles.css` | `mise run assets` |
| Alpine components | `static/app.js` | Rebuild the Go binary to embed changes |
| Prism language bundle | `build-editor.mjs` | `mise run assets` |
| SQLite schema and named queries | `db/migrations/*.sql`, `db/queries.sql` | `mise run sqlc` |

Regenerate and commit tracked outputs with their sources. These include `view_templ.go`, `internal/store/*.go`, `static/app.css`, `static/alpine.js`, and `static/prism.js`. Avoid editing them by hand. For new build inputs, check `mise.toml`, `.air.toml`, `.dockerignore`, and Dockerfile copy steps.

## Behavior to preserve

- Use templ escaping for user input. Only pass trusted, escaped formatter output to `templ.Raw`.
- Keep the editor's Prism highlighting and the viewer's Chroma highlighting in sync when adding languages. Line numbers, wrapping, and colors must leave saved, copied, and raw text unchanged.
- Blank titles display as `Snippet: {id}`. Save snippets and tags in one transaction. Tag filters must compose with search, language, favorites, and pagination.

## Database changes

Goose applies embedded migrations before the HTTP server starts. sqlc reads the same migration directory.

1. Stop Air before creating a migration so a rebuild cannot apply an unfinished file.
2. Run `mise run goose create <name> sql`, replacing `<name>` with a descriptive name. Add Up and Down sections. Leave applied migrations unchanged.
3. Update named queries and run `mise run sqlc` and `mise exec -- sqlc vet`.
4. Test fresh startup and upgrades with existing snippets in `migration_test.go`. Use disposable databases for rollback tests. The initial Down migration deletes the snippets table.

## Verification and releases

Format changed Go files with `gofmt`. Run `mise run test`, `go vet ./...`, and `git diff --check`. Add regression coverage in `main_test.go` for handler changes. For editor changes, check both new and existing snippets with plain text and highlighted code.

The repository's `compose.yaml` builds locally. The README shows GHCR installation. Both mount `./data` at `/data`. Keep local databases, backups, and credentials out of Git.

When a release is requested, verify the new `vX.Y.Z` tag is unused and points to the tested commit before pushing it. The release workflow publishes Linux AMD64 and ARM64 images to `ghcr.io/nollidnosnhoj/stashe` with the version and `latest` tags, then creates the GitHub release. Verify both jobs.

# Cairnage: port Mysticora to Go and SQLite

- Get a playable engine to beta testers as soon as possible.
  Preserve the game rules and state changes in the source.
  Byte-identical output is not a goal or a release gate.
- Use the February 6, 2008 Access extraction as the working baseline.
  In the local sibling checkout, see `../gae/reference/2008-02-06/` for `vba/`, `sources.tsv` and `database.md`, and `../gae/recommending-a-baseline.md` for differences from older exports.
  Prefer the recovered source over earlier Go ports.
- The original cannot run on our macOS/Linux setup and some components may be missing.
  Use source inspection and local tests.
  Do not block progress on reproducing a historical run.

## Work in this order

1. **Model the database.**
   Map Access tables, linked stores and SQL Server objects to SQLite.
   The SQL Server world alone omits game state held in Access.
   Cross-check field types, nullability, defaults, keys, relationships, constraints and triggers against how the game reads and writes them.
   Test representative valid and invalid writes and trigger effects in a fresh database with foreign keys enabled.
2. **Migrate data.**
   Load legacy data into a fresh schema.
   Reconcile row counts, keys and representative values, then run `PRAGMA integrity_check` and `PRAGMA foreign_key_check`.
   Investigate discrepancies before changing constraints or transforming values.
   Account for rejected rows explicitly.
   Keep the resulting database available locally for inspection and engine tests.
   Keep player data and credentials out of Git and GitHub issues.
3. **Port the engine as written.**
   Test orders, state transitions and failure paths against the source.
   Apply the rules below when behavior looks wrong or is unclear.
4. **Defer GPU**, the player interface for writing orders, until the engine is ready for beta testing.

## Distinguish bugs from undefined behavior

- **Defined but buggy:**
  File an issue for a separate fix and implement the bug anyway.
  If the original crashes on a given input, panic in Go under the same conditions.
  Test that failure in the default suite.
  Preserve errors the original handles as handled errors.
- **Undefined or missing:**
  File an issue, infer intent from surrounding code and data, record the assumption in the issue and implement it.
  For example, if the first row matters but the query lacks `ORDER BY`, choose an explicit, defensible order.
  Do not try to reverse-engineer Access's incidental row order.
- Keep tests for defined behavior in `go test ./...`.
  Put only tests whose expectations depend on unresolved behavior behind the Go build tag `legacy_undefined` (`go test -tags=legacy_undefined ./...`).
  Link them to the issue.
  Report their failures separately; they do not block unrelated work.
  Never use the tag to hide a porting error.
- Create or update issues in `mdhender/cairnage` and assign them to `@me` (`gh issue create --assignee @me`).
  Include the source location, triggering conditions and game impact.
  If GitHub is unavailable, report what still needs filing and continue.

## Laravel application

- The repository root is also a Laravel for Go application in the same Go module, `app`, which matches the Laravel starter so framework upgrades apply cleanly.
  It lives in `bootstrap/`, `routes/`, `handlers/`, `models/`, `commands/`, `database/`, `resources/` and `tests/`.
- Keep the engine independent: nothing under `internal/` or `cmd/` may import `go.laravel.com` or the application packages.
  The offline workflow in BETA.md must run without Laravel, `.env` or Node.js.
- Check the installed framework docs instead of guessing APIs from Laravel for PHP.
  Load the matching skill under `.agents/skills/`, starting with `writing-laravel-go-apps`.
- Copy `.env.example` to `.env` and run `laravel key:generate` and `laravel migrate` before `laravel dev`.
  Never commit `.env`, SQLite files or build output.
- Run `npm run check` and `npm run build` after frontend changes, and `go test ./...` after Go changes.

## Delivery

- Test locally only.
  Do not set up GitHub Actions, subscribe to CI or wait for remote checks.
- Commit only to `main`.
  You may commit and push directly to `main` once `go test ./...` passes locally and code changes include the appropriate SemVer bump in `internal/engine/version.go`.
  Documentation-only changes need no version bump.

## Documentation

- In Markdown files, put each sentence on its own line, so a diff shows exactly which sentences changed.
  Don't wrap a sentence across lines; continue a list item's later sentences on indented lines.
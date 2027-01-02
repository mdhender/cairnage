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

## Dev Sign-In

With `APP_ENV=local`, `GET /__dev/log-me-in/<email>?returnTo=<path>` logs in as that email, creating the user and player account if needed, for example `/__dev/log-me-in/dev@example.com?returnTo=/reports`.
Open it in the browser session you test with; `curl` does not sign the browser in.
Elsewhere, the route does not exist.

To screenshot a page of the running app, use `node tools/screenshot/screenshot.mjs` instead of an ad-hoc browser script.
It signs in through this route with `--as <email>`, waits for the page and its fonts, can capture one element (`--selector`, `--contains`, `--index`), and prints JSON; its header lists the options.
For example, `node tools/screenshot/screenshot.mjs --as wraith@example.com --path '/games/10/positions/5/report?lang=de' --selector 'article:has(h3)' --index 1 --out .amp/in/artifacts/gwynna-de.png` captures the second character card of a report.

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.
- Commit directly to `main`; do not create branches. Coding agents are authorized to commit after a change once all tests pass (`go test ./...`).
- Name the issue a commit works on in its message, in the trailer block above the Amp trailers: `Fixes #N` when the commit resolves the issue, `Refs #N` when it only advances it. When work spans several commits, only the last one says `Fixes`.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.

## Delivery

- Test locally only.
  Do not set up GitHub Actions, subscribe to CI or wait for remote checks.
- Commit only to `main`.
  You may commit and push directly to `main` once `go test ./...` passes locally and code changes include the appropriate SemVer bump in `internal/engine/version.go`.
  Documentation-only changes need no version bump.

## Documentation

- In Markdown files, put each sentence on its own line, so a diff shows exactly which sentences changed.
  Don't wrap a sentence across lines; continue a list item's later sentences on indented lines.
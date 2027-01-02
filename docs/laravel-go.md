# Laravel Go integration plan

Cairnage will use one Go module, one SQLite database for the Laravel application and one independent SQLite file per game.
A gamemaster must be able to back up, restore, clone or upgrade one world without changing another world or restoring application accounts.
The [offline turn workflow](../BETA.md) must continue to work without starting Laravel.

## Laravel selects the world and the engine runs it

| Owner         | Responsibility | Location |
| ------------- | -------------- | ----------------- |
| Application   | Accounts, sessions, game registry and access permissions    | `storage/application.sqlite` |
| Game          | Characters, positions, orders, reports and simulation state | `storage/games/<game>/world.sqlite` |
| Engine        | Game rules, state transitions and offline operations        | `internal/engine` |
| Shared schema | Embedded SQLite baseline and snapshot boundary              | `internal/gameschema` |

Laravel resolves a game identifier through the registry and supplies the selected connection or file path to the engine.
The engine uses `database/sql` and has no dependency on Laravel or the registry.
Existing commands under `cmd/` can still select a world directly.
Keep transactions under one owner: operations on Laravel's underlying `*sql.DB` do not join a Laravel transaction.
Pass the world's `Pool()` to engine functions such as `OpenGamemasterTasks` and `CompleteGamemasterTask` outside any Laravel transaction on that world.
The engine opens its own transactions, so a call made inside one waits for the caller's write lock and fails after the busy timeout.

## Local application storage

Copy `.env.example` to `.env`, then run `laravel key:generate` and `laravel migrate`.
`DATABASE_URL=sqlite:storage/application.sqlite` holds accounts, sessions, cache, queued jobs and the `games` registry, and nothing else.
A relative path resolves against the application's base path; use `sqlite:///absolute/path.sqlite` to keep the file elsewhere.
`laravel migrate` runs only the migrations in `database/migrations`, so it never creates engine tables or opens a world.

Each registry row has a stable identifier of lowercase letters, digits and single hyphens, at most 64 characters, such as `perditia`.
The application resolves it to `storage/games/<identifier>/world.sqlite` and rejects any other identifier, so a world path cannot leave `storage/games`.
Identifiers are lowercase so two games cannot share a world on a case-insensitive filesystem.
The engine receives only the resolved file or connection and never reads the registry.

Git ignores `.env`, everything under `storage/games`, and every `*.sqlite`, `*.db` file and SQLite sidecar such as `-wal`, `-shm` and `-journal`.
The `storage` directory lies outside `public`, so the web server never serves these files.
The legacy `games/` directory at the repository root stays ignored and is not part of the registry.

## Application and game migrations run separately

Register only application migrations from `database/migrations` and framework migrations with the default `laravel migrate` command.
Selecting another connection alone would still run the application's migration list.
Instead, construct a Laravel `db.Migrator` with the selected world connection and the game-only list from `database/game/migrations`.
Each file records its own migration history.
`migrations.Open(path)` in that package opens a dedicated pool for one resolved world file, and `migrations.Migrate(ctx, world)` applies its pending game migrations.
The first migration installs the complete baseline in Laravel's migration transaction, so a failure leaves neither schema nor migration record.

| Command                              | Effect |
| ------------------------------------ | ------ |
| `laravel game:create <game>`         | Create and register a new world with an empty, migrated schema |
| `laravel game:migrate <game>`        | Apply pending game migrations to one existing world |
| `laravel game:migrate:status <game>` | Show that world's migration history and pending changes |

`game:create` rejects an invalid identifier, a registered game and an existing `storage/games/<game>` directory before it opens any file.
It claims a new directory, migrates the world, then adds the registry row.
If either step fails, it removes the directory and leaves no registry row.

`game:migrate` and `game:migrate:status` accept only registered games whose world file already exists, so they never create a world.
They also reject a world without a `migrations` table instead of replaying the baseline over existing tables.
Such worlds wait for [adoption](https://github.com/mdhender/cairnage/issues/216).

Creating a world installs the schema only.
An empty schema has no lookup data or positions and cannot run a turn; populating a world remains the job of the historical importer in `cmd/migrate`.

## Fresh worlds and historical imports share one baseline

Keep the [generated SQLite schema](../SCHEMA.md) intact, including its strict tables, constraints, indexes and triggers.
Enable foreign keys and disable recursive triggers on every game connection.
Keep worlds on SQLite's default rollback journal, as the engine and the importer do.
Laravel's SQLite driver switches every file it opens to WAL, so game connections use their own driver with the same settings minus WAL.
A world then stays one file that can be copied when no turn is running, opened read-only, or opened without writing to its header.

- For a fresh world, execute the complete SQL through the migration context so Laravel commits the schema and migration record together.
- For a historical import, preserve `cmd/migrate` and `CreateSnapshot`: create tables and indexes, load rows with deferred foreign keys, then install triggers in the same transaction.
  Installing triggers earlier could change imported state.
- For an existing world without migration history, verify the schema against the frozen baseline before recording it as applied.
  Reject mismatches without modifying the file and never replay baseline DDL over populated tables.

Freeze the baseline once released and apply later changes through forward migrations.
Keep original worlds and `games/perditia/start.db` read-only during rehearsals.

## Implementation order

Batches 2 and 3 can proceed independently after the engine moves.
The player interface remains out of scope.

| Batch | Issue | Depends on | Exit condition |
| ----: | ----- | ---------- | -------------- |
|     1 | [Move the engine](https://github.com/mdhender/cairnage/issues/209)             | None    | All five commands build and engine behavior stays unchanged |
|     2 | [Extract the shared schema](https://github.com/mdhender/cairnage/issues/210)   | 1       | Direct creation and snapshot import preserve schema and rollback behavior |
|     3 | [Install Laravel Go](https://github.com/mdhender/cairnage/issues/211)          | 1       | The starter application and offline tools build in one module |
|     4 | [Isolate application storage](https://github.com/mdhender/cairnage/issues/212) | 3       | Default migrations touch no worlds |
|     5 | [Migrate individual games](https://github.com/mdhender/cairnage/issues/213)    | 2, 3, 4 | Game definitions match the baseline and rerunning applies nothing |
|     6 | [Add game commands](https://github.com/mdhender/cairnage/issues/214)           | 5       | Commands target only the requested world and handle failures safely |
|     7 | [Verify two-world isolation](https://github.com/mdhender/cairnage/issues/215)  | 6       | Engine writes and migrations leave the other world and application data unchanged |
|     8 | [Adopt historical worlds](https://github.com/mdhender/cairnage/issues/216)     | 7       | A verified private copy gains migration history without changing game state |

## Local verification

Run `go test ./...` and report `go test -tags=legacy_undefined ./...` separately against the pre-move baseline.
After installing Laravel, run the application tests and frontend build locally.
Compare `sqlite_schema` definitions, excluding SQLite internals and migration metadata, and exercise representative constraints, trigger effects and late migration failures.
Use two synthetic worlds with overlapping IDs to catch wrong-world writes and run an offline simulation on a disposable copy.
`TestEngineChangesOnlyTheSelectedWorld` in `tests/feature` does this: it completes a gamemaster task and migrates one world, then checks the other world byte for byte and the application's rows.
Check `PRAGMA integrity_check` and `PRAGMA foreign_key_check` and reconcile historical row counts, keys and representative values before and after adoption.
Keep private databases, player data and credentials out of Git and GitHub.

See Laravel Go's [installation](https://laravel.com/go/docs/0.x/installation), [database](https://laravel.com/go/docs/0.x/database) and [migration](https://laravel.com/go/docs/0.x/migrations) guides.

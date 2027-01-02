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
| `laravel game:adopt <game>`          | Verify an existing world without history, record the baseline, migrate and register it |

`game:create` rejects an invalid identifier, a registered game and an existing `storage/games/<game>` directory before it opens any file.
It claims a new directory, migrates the world, then adds the registry row.
If either step fails, it removes the directory and leaves no registry row.

`game:migrate` and `game:migrate:status` accept only registered games whose world file already exists, so they never create a world.
They also reject a world without a `migrations` table instead of replaying the baseline over existing tables.
Such worlds need adoption first.

Creating a world installs the schema only.
An empty schema has no lookup data or positions and cannot run a turn; populating a world remains the job of the historical importer in `cmd/migrate`.

## Historical worlds join the registry by adoption

`cmd/migrate`, `cmd/clean`, `cmd/seed` and `cmd/simulate` write worlds with the complete baseline and game data but no migration history.
`laravel game:adopt <game>` takes such a world at `storage/games/<game>/world.sqlite` and gives it that history without running the baseline DDL.
Before it writes anything, it compares every table, index and trigger definition in the world with the frozen baseline and runs `PRAGMA integrity_check` and `PRAGMA foreign_key_check`.
It names the first differing object, such as a missing trigger or an extra table, and rejects the world if anything differs or either check fails.
A rejected world keeps its bytes and stays unregistered.
Otherwise it records the baseline as applied, checking the schema again inside that transaction, then applies pending forward migrations and registers the game if needed.
Game rows are never rewritten, and triggers never fire on imported state, so the importer's tables, rows, then triggers order still holds.
Adopting an adopted world applies only pending migrations, like `game:migrate`, and leaves an up-to-date world byte for byte unchanged.

Adopt a private copy, never the original.
From the repository root, with no turn running on the source:

```sh
umask 077
mkdir storage/games/perditia
install -m 600 games/perditia/start.db storage/games/perditia/world.sqlite
laravel game:adopt perditia
laravel game:migrate:status perditia
```

`install -m 600` gives the copy a writable mode; a plain `cp` of the read-only `start.db` produces a read-only copy that adoption cannot write, and it fails without changing the file.
To rehearse, set `APP_BASE_PATH` to a disposable directory with its own `.env` and `laravel migrate`, so the rehearsal registry and world stay apart from the real ones.
Compare `sqlite3 -readonly world.sqlite .dump` before and after adoption: only the `migrations` table, its rows and its `sqlite_sequence` entry should differ.

## Back up, recover and upgrade one world

Each world is one rollback-journal file, so a backup is a copy of that file taken while no turn, migration or adoption runs on it.
Use `sqlite3 -readonly world.sqlite ".backup backup.sqlite"` to copy it consistently even if a reader is open.
Keep backups under `storage/games` or another private directory; they hold player data and must stay out of Git, issues and chat.

To upgrade a world, back it up, run `laravel game:migrate:status <game>` to see pending migrations, then `laravel game:migrate <game>`.
Each migration commits with its record, so a failed migration leaves the world at the last successful one; fix the cause and run it again.
To recover, stop work on the game, move the damaged `world.sqlite` aside and install the backup in its place with mode 600.
The registry row stays as it is, since it names only the game, and the restored file's own `migrations` table says which migrations it has.
Run `game:migrate <game>` afterwards to bring the restored world up to date.
Restoring a world never touches application accounts or other worlds.

## Fresh worlds and historical imports share one baseline

Keep the [generated SQLite schema](../SCHEMA.md) intact, including its strict tables, constraints, indexes and triggers.
Enable foreign keys and disable recursive triggers on every game connection.
Keep worlds on SQLite's default rollback journal, as the engine and the importer do.
Laravel's SQLite driver switches every file it opens to WAL, so game connections use their own driver with the same settings minus WAL.
A world then stays one file that can be copied when no turn is running, opened read-only, or opened without writing to its header.

- For a fresh world, execute the complete SQL through the migration context so Laravel commits the schema and migration record together.
- For a historical import, preserve `cmd/migrate` and `CreateSnapshot`: create tables and indexes, load rows with deferred foreign keys, then install triggers in the same transaction.
  Installing triggers earlier could change imported state.
- For an existing world without migration history, `game:adopt` verifies the schema against the frozen baseline before recording it as applied.
  It rejects mismatches without modifying the file and never replays baseline DDL over populated tables.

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

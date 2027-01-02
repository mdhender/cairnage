# Game database reference

`engine.OpenDatabase(ctx, path)` opens a SQLite file with `modernc.org/sqlite`.
Every connection enforces foreign keys and allows nested triggers without direct recursion.
The caller closes the returned `*sql.DB`.

`engine.CreateSchema(ctx, db)` installs [schema.sql](internal/gameschema/schema.sql) in one transaction.
Package `gameschema` embeds that file as the one authoritative baseline for the engine, the historical importer and game migrations.
`gameschema.Baseline()` returns the complete SQL, and `gameschema.Split()` divides it at the snapshot boundary.
A name conflict rolls back the installation.
The schema contains no player data, lookup rows or placeholder IDs.
An empty database cannot run a turn.

## Catalog coverage

The [GAE inventory](https://github.com/mdhender/gae/tree/4591ed668f34bc0d2d5918a617b264dcf5228af0/reference/schemas) supplies the metadata.
One SQLite file holds all 509 application tables visible to the February 6, 2008 engine plus 55 additional setup tables.
System tables, forms and saved Access queries are outside the storage model.

| Store                        | Tables | Mapping |
| ---------------------------- | -----: | ------- |
| Access engine                |    127 | Local staging, scratch and report tables |
| SeaJay                       |     24 | June 2008 linked fields, including game status, accounts, positions and move logs |
| Setup front end and pictures |     12 | Download status, ID mapping and picture data |
| World                        |    333 | February names and order, May 2008 SQL Server constraints, [building origin from 2005](https://github.com/mdhender/cairnage/issues/3) |
| Mail                         |      8 | May 2008 SQL Server catalog |
| Setup                        |     59 | Four Access links and 55 other tables from the 2008 MySQL dump. VBA also opens the store directly. `setup_tdta_USD_rate` distinguishes the setup copy from SeaJay's `tdta_USD_rate`. |
| Website                      |      1 | `tdta_move_news` using the matching fields in the later website dump |

## Storage conventions

- `STRICT` tables use bounded integers for legacy integer types, 0/1 for Jet Boolean and SQL Server bit, and `REAL` for floating-point values.
  Setup's signed tiny integers can also hold −1.
- Access Currency and setup `DECIMAL(20,4)` use signed 64-bit integer ten-thousandths.
  For example, a move line costing 0.03 stores 300.
  Migration must reject out-of-range values rather than round them.
- Text widths count characters.
  SQLite `NOCASE` folds ASCII only.
  Dates use SQLite-readable text, with UTC clock defaults.
  Setup fields with an explicit zero-date default also accept that sentinel.
  Pictures and other binary fields use `BLOB`.
- AutoNumber and identity fields use `INTEGER PRIMARY KEY AUTOINCREMENT`.
  On `trel_bank_loan`, `trel_report_x_picture` and `trel_warrant_x_offense_description`, the old composite key remains unique and the generated ID is globally unique within the table.
  Natural integer keys use `INT` to avoid implicit row IDs.
- SQL Server unique indexes count NULL as a value.
  Partial indexes enforce this where SQLite would otherwise allow duplicates.
  [Integer divisions in SQL defaults](https://github.com/mdhender/cairnage/issues/1) retain their original arithmetic.

## Write behavior

The model includes 544 SQL Server checks and 79 foreign keys: 27 enforced Jet relationships, 45 enabled world keys, six mail keys and the inferred building-origin key.
  Disabled native keys stay disabled.
  `PRAGMA foreign_key_check` does not check relationships implemented only by triggers.

`engine.CreateSnapshot` loads historical data after creating tables and before installing triggers, with foreign keys deferred until commit.
  Three checks use `BEFORE INSERT` and `BEFORE UPDATE OF` triggers because [37 historical rows](https://github.com/mdhender/cairnage/issues/5) violate them.
  This preserves those rows while enforcing the predicates on new rows and writes to the checked columns.
  The other 541 checks apply during import too.

The 707 world triggers contribute 3,239 steps.
SQLite splits update checks by `UPDATE OF` guard, including the [spell priority guards](https://github.com/mdhender/cairnage/issues/4).
Rejections roll back the transaction with the source error number and step.
SQLite pairs old and new values per row; [bulk operations and sibling trigger order](https://github.com/mdhender/cairnage/issues/2) may differ from SQL Server.
Two additional triggers maintain setup timestamps.

## Regeneration and verification

Go embeds the checked-in SQL in `internal/gameschema`, which depends only on the standard library.
Builds and tests require neither Python nor the legacy archives.
`CGO_ENABLED=0 go test ./...` exercises fresh files, constraint failures, trigger effects, rollback and integrity checks.

From the repository root, `python3 tools/schema.py ../gae/reference/schemas > internal/gameschema/schema.sql` regenerates the SQL with Python 3.10+ and SQLite 3.37+.
The generator checks field counts and update guards and prepares insert, update and delete statements for every table before emitting the schema.

The first game migration in `database/game/migrations` installs this baseline, and worlds that ran it never run it again.
The baseline is therefore frozen, and a test pins its SHA-256.
Change the game schema with a forward migration in `database/game/migrations`, not by editing or regenerating `schema.sql`.

## Rebuild the private snapshot

The importer requires the original ZIPs under `../channing`, the inventory above in `../gae`, MDB Tools (`mdb-count` and `mdb-export`) and the [Shadowcairn backup reader](https://github.com/mdhender/shadowcairn/tree/c191caca05230d6919bbeea7bd8f5e5bc6e741fa/legacy/bakdump).
Run from this repository with a new output filename:

```sh
CGO_ENABLED=0 go -C ../shadowcairn build -o "$PWD/.amp/in/bakdump" ./legacy/bakdump
CGO_ENABLED=0 go run ./cmd/migrate -bakdump .amp/in/bakdump cairnage.db > migration.log
```

The command checks the eight archive member hashes, stages private exports and creates one owner-only SQLite file.
It refuses to replace a file.
Keep the snapshot private: it includes mail, setup data and scratch records.
Use a disposable copy for engine tests.
Never deliver messages from this snapshot.

The expected total is 802,038 rows: 780,938 world, 8,547 mail, 5,006 engine, 211 SeaJay, 587 setup front end, 526 pictures and sources, 6,207 setup and 16 website news.
Counts refer to decoded records, not SQL Server's cached `sysindexes.rowcnt`.
The reader does not replay transaction logs.
These archives span different dates and do not represent a synchronized live turn.

- The importer trims trailing spaces from 61 order-parameter codes so all 311 rows match order definitions.
  The missing building origin uses [scenario ID 1](https://github.com/mdhender/cairnage/issues/3) for all 20,948 buildings.
  This is an assumption about their source, not evidence of individual ownership.
- The migration log lists each table's count, SQLite integrity and foreign-key results, and a separate audit of 807 world insert checks.
  The baseline contains [660 NULL references](https://github.com/mdhender/cairnage/issues/7) that would fail those checks on a new insert.
  All non-NULL keys in that audit resolve.
- [SeaJay has no live accounts or positions](https://github.com/mdhender/cairnage/issues/6).
  The setup records cannot substitute for them.
  The original engine deletes queued orders for missing positions.

## Build a Game 10 snapshot for engine tests

Use `-game10` on the migration command above to populate the same SQLite file after archive reconciliation.
The command also requires `mysproj/Backup/SEAJAY2001_IN_DM.MDB` under the archive root.

```sh
CGO_ENABLED=0 go run ./cmd/migrate -game10 -bakdump .amp/in/bakdump cairnage.db > migration.log
```

The importer adds 11 positions, 11 synthetic accounts, 11 synthetic addresses and 21 report-format links (802,092 rows total).
Position 11 remains inactive.
Game 1 and the two empty Game 10 slots are excluded.
The day 51 backup supplies only position IDs, main characters, active flags and format links.
Players start in free mode on day 225 with zero turn, move and report counters and pickup instead of email.
The test credentials are predictable.
Keep the file offline and private: the other stores still contain historical data.

The ownership check follows two levels of character control from `msim_day_end.txt:3005–3028`.
It confirms all 37 cached assignments and finds one additional character for position 5.
It leaves the imported cache unchanged.

## Build the Game 10 starting world

`cmd/clean` turns the Game 10 snapshot into a world without positions for seeding.
It reads the snapshot read-only, refuses to replace its output and produces the same file on every run.

```sh
CGO_ENABLED=0 go run ./cmd/clean -source cairnage.db -out games/perditia/start.db
```

`engine.CleanWorld` applies the plan approved in Phase 5 Batch 1, with foreign keys and triggers enabled.

- It removes the 11 positions, their accounts and the 34 player-created characters they control, following #15 to any depth.
  The 10 groups those characters lead and the 8 soldier units they raised go too.
- Removal takes every row the triggers attach to these objects, plus training results, which have no trigger.
  It deletes the 43 texts and 68 equipment sets that only removed characters used.
  Shared texts, prototype deeds and scenario rumors stay, though removed characters had committed or known them.
- Scenario characters 93007, 93012 and 93018 become independent residents.
  Character 93032 stays as the independent lord of estate 92113 with its two garrison units.
  His travel group moves from map 1 to the estate's area, (22, 15) on Perditia ([#174](https://github.com/mdhender/cairnage/issues/174)).
- Survivors in removed groups move to the group's location through `Remove_Character_From_Group`.
  The four settlement buildings that removed characters owned lose their owner.
- It clears mail, reports, setup submissions and download history, scratch tables and run logs in 67 tables.
  Report 0 is a sentinel and stays, as does Game 1 report 643, which Game 1's game master task still names.
- It clears the Game 10 global message in the game row and its setup copy.
- It recalculates cached ownership with the day-end routines and checks that no reference reaches a removed object.
  Two Game 1 settlement caches stay stale (#43).

The clean world keeps all 900 areas, 10 settlements and markets, 32 trade routes, 416 estates, roads, rivers and population.
It runs days without warnings.
Without positions, `Effects_Of_Supply` feeds no one, so markets and fertility change only on production days.

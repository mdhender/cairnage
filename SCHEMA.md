# Game database reference

`cairnage.OpenDatabase(ctx, path)` opens a SQLite file with `modernc.org/sqlite`. Every connection enforces foreign keys and allows nested triggers without direct recursion. The caller closes the returned `*sql.DB`.

`cairnage.CreateSchema(ctx, db)` installs [schema.sql](schema.sql) in one transaction. A name conflict rolls back the installation. The schema contains no player data, lookup rows or placeholder IDs. An empty database cannot run a turn.

## Catalog coverage

The [GAE inventory](https://github.com/mdhender/gae/tree/4591ed668f34bc0d2d5918a617b264dcf5228af0/reference/schemas) supplies the metadata. One SQLite file holds all 509 application tables visible to the February 6, 2008 engine plus 55 additional setup tables. System tables, forms and saved Access queries are outside the storage model.

| Store | Tables | Mapping |
| --- | ---: | --- |
| Access engine | 127 | Local staging, scratch and report tables |
| SeaJay | 24 | June 2008 linked fields, including game status, accounts, positions and move logs |
| Setup front end and pictures | 12 | Download status, ID mapping and picture data |
| World | 333 | February names and order, May 2008 SQL Server constraints, [building origin from 2005](https://github.com/mdhender/cairnage/issues/3) |
| Mail | 8 | May 2008 SQL Server catalog |
| Setup | 59 | Four Access links and 55 other tables from the 2008 MySQL dump. VBA also opens the store directly. `setup_tdta_USD_rate` distinguishes the setup copy from SeaJay's `tdta_USD_rate`. |
| Website | 1 | `tdta_move_news` using the matching fields in the later website dump |

## Storage conventions

- `STRICT` tables use bounded integers for legacy integer types, 0/1 for Jet Boolean and SQL Server bit, and `REAL` for floating-point values. Setup's signed tiny integers can also hold −1.
- Access Currency and setup `DECIMAL(20,4)` use signed 64-bit integer ten-thousandths. For example, a move line costing 0.03 stores 300. Migration must reject out-of-range values rather than round them.
- Text widths count characters. SQLite `NOCASE` folds ASCII only. Dates use SQLite-readable text, with UTC clock defaults. Setup fields with an explicit zero-date default also accept that sentinel. Pictures and other binary fields use `BLOB`.
- AutoNumber and identity fields use `INTEGER PRIMARY KEY AUTOINCREMENT`. On `trel_bank_loan`, `trel_report_x_picture` and `trel_warrant_x_offense_description`, the old composite key remains unique and the generated ID is globally unique within the table. Natural integer keys use `INT` to avoid implicit row IDs.
- SQL Server unique indexes count NULL as a value. Partial indexes enforce this where SQLite would otherwise allow duplicates. [Integer divisions in SQL defaults](https://github.com/mdhender/cairnage/issues/1) retain their original arithmetic.

## Write behavior

The model includes 544 SQL Server checks and 79 foreign keys: 27 enforced Jet relationships, 45 enabled world keys, six mail keys and the inferred building-origin key. Disabled native keys stay disabled. `PRAGMA foreign_key_check` does not check relationships implemented only by triggers.

The 707 world triggers contribute 3,239 steps. SQLite splits update checks by `UPDATE OF` guard, including the [spell priority guards](https://github.com/mdhender/cairnage/issues/4). Rejections roll back the transaction with the source error number and step. SQLite pairs old and new values per row; [bulk operations and sibling trigger order](https://github.com/mdhender/cairnage/issues/2) may differ from SQL Server. Two additional triggers maintain setup timestamps.

## Regeneration and verification

Go embeds the checked-in SQL. Builds and tests require neither Python nor the legacy archives. `CGO_ENABLED=0 go test ./...` exercises fresh files, constraint failures, trigger effects, rollback and integrity checks.

From the repository root, `python3 tools/schema.py ../gae/reference/schemas > schema.sql` regenerates the SQL with Python 3.10+ and SQLite 3.37+. The generator checks field counts and update guards and prepares insert, update and delete statements for every table before emitting the schema.

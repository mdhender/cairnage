# Phase 5: A supervised two-player beta

Prepare a Game 10 world that the game master can run by hand for three consecutive five-day turns.
Give one tester an outdoor party and the other a town start.
Each tester gets a private starting brief, writes text orders and uses only their own reports to continue.
Keep the workflow scriptable.
Defer services, email and the GPU.

The [Phase 4 rehearsal](../ORDERS.md#beta-decision-two-prepared-starts-only) proved two turns on a prepared copy.
It used existing positions with synthetic logins and local inboxes.
The [beta brief](alpha-beta-testing.md) also requires a cleaned world, newly seeded positions and a round trip through `pbem.pbbgaming.com`.
A local rehearsal alone cannot clear the exchange for use.

Follow [AGENTS.md](../AGENTS.md) throughout.
Preserve defined February 2008 behavior.
Keep the original database read-only and all working databases, credentials, moves, reports and identifying details private.
Use synthetic testers until the owner approves opening the beta.

## Batch 1. Inventory the world before removal

The imported Game 10 has one map: **Perditia**, ID 10, with 900 areas.
Confirm the five-day cycles on the actual input before proceeding.

1. Produce a read-only inventory of every table referring to the map or historical positions, directly or indirectly.
   Trace object type and ID pairs, cached ownership, links and triggers as well as foreign keys.
   Include accounts, queued work, communications, history and free text that could reach a new report.
2. For each table, show counts and the proposed disposition: retain, reassign to the game master, clear or remove.
   Distinguish independent residents and world infrastructure from player-controlled objects.
   Trace followers, nested groups, units, estates and residences using [#15](https://github.com/mdhender/cairnage/issues/15).
3. Run one day on an untouched disposable copy.
   Record baseline warnings, economic activity and map counts for comparison.

**Stop before deletion.**
Show the owner the table list and proposed ownership transfers.
Obtain approval for the cleanup scope before Batch 2, even on a copy.
Exchange discovery in Batch 5 can proceed independently.

## Batch 2. Build a clean starting world

Apply the approved removal plan to a fresh private copy.
Make the process repeatable from the imported source.
Keep foreign keys and triggers enabled.
Recalculate control and physical ownership and check for stale references, including references that could attach old orders or reports to reused IDs.

Reconcile every count against Batch 1.
Verify that settlements, independent residents, markets, roads, rivers and all 900 areas survive.
Run a day on a separate copy of the result and inspect simulation warnings as well as the exit status.
Demonstrate that the economy advances.
Investigate warnings against the baseline and record unresolved defects rather than suppressing them.
Require a warning-free world day before release.
Retain a pristine local starting copy for reseeding.

## Batch 3. Seed two playable positions

Build `cmd/seed` around reusable Go operations such as `CreatePosition` and `CreateCharacter`.
Read a plain data file with synthetic account and position details, characters, starting locations, gear and supplies.
Provide a safe example and reject duplicate identities, invalid locations and inconsistent ownership without leaving a partial position.
Provision the first position directly to avoid [#71](https://github.com/mdhender/cairnage/issues/71).
Leave the original setup download [#68](https://github.com/mdhender/cairnage/issues/68) out of scope.

- Outdoors: supply an equipped travel set, food, a usable route and the skills to forage.
  Verify `MOV` and `MOVT` after reopening the world.
- In town: provide funds, provisions, a trainable skill and access to paid work.
  Check that the market has stock, a public building is present and a living independent recruit is available.
  Refusal is a valid outcome.

Generate both initial reports on the same date.
Give each player only the missing public facts needed for their start, with usable IDs.
Check the starter moves against the reports and briefs without consulting SQLite.
Repeat from the clean copy with no hand edits.

## Batch 4. Verify private reports and recovery locally

Extend the [offline rehearsal](../ORDERS.md#run-two-five-day-turns) to the seeded world.
Check the initial report, a control change, an attempt to order another position's character, a refused action and a false condition carried across a report date.
Verify charges, remaining retries and the next move each player can write.

Use distinct synthetic markers to detect leaked orders, account headers and private holdings.
Check addressed events after control changes ([#69](https://github.com/mdhender/cairnage/issues/69)) and first-report header masking in both languages ([#76](https://github.com/mdhender/cairnage/issues/76)).
Check what the player actually receives, including compiler feedback.
Block delivery on any disclosure.

Rehearse a missing or rejected move and a failed day before releasing reports.
Replay that day's `before.db` and `moves/` into a fresh directory.
Compare durable state, costs, queue and recipients with the corresponding successful day.
Later days reseed from the clock.
Show how to resume to the report date without applying moves twice or publishing a partial turn.

## Batch 5. Verify the exchange contract, then connect it

First obtain the exchange documentation or authorized test access.
Summarize authentication, upload and download paths, file names, position mapping, turn selection, replacements and delivery acknowledgments for the owner **before writing integration code**.
Identify missing information explicitly.
Keep working locally if the exchange is unavailable.

Resolve the credential boundary at this review.
`verifyMove` in `moves.go` requires a login, account and password in `begin_Mys`.
Exchange credentials must never enter move files.
Confirm whether isolated synthetic game credentials are acceptable in unchanged files.
If all passwords are forbidden, stop for a decision: unchanged files and the current engine header cannot meet both requirements.
Do not bypass verification.

After review, script a pull into a fresh inbox and a separate, explicit publication step.
Bind the authenticated sender to the assigned position independently of file contents.
Reject mismatches, duplicates without a defined replacement rule and stale submissions.
Verify unchanged file contents, interrupted transfers, safe reruns and denial of cross-player downloads with two test accounts.
Publish only the intended report, never the world, checkpoints or inbox.
Obtain approval before sending files to the external system.

## Batch 6. Rehearse three turns and decide

Write `BETA.md` for the operator and include a short player handout.
Cover setup, private briefs, file exchange, deadlines, missing moves, simulation, inspection, recovery, publication and which completed `world.db` starts the next turn.
Include a safe stop procedure for wrong recipients, warnings or failed integrity checks.

Run the handout and runbook from a fresh seed with two synthetic positions.
Exchange the initial reports, then complete **three consecutive five-day cycles** with hand-written moves and private reports through the exchange both ways.
Use new output directories and inboxes each turn.

1. Organize, equip, travel and forage outdoors.
   Earn money, buy goods and try a public service in town.
2. Use reported IDs to choose a follow-up route, search, negotiate employment and train.
   Include conditional orders and verify the response to refusal.
3. Act on the previous outcomes, including a failed attempt or deferred order.
   Have each player identify a valid fourth move without new hints or database edits.

Record dates, expected and actual recipients, accepted and rejected orders, warnings, interventions and recovery results without private data.
Require `PRAGMA integrity_check` to return `ok` and `PRAGMA foreign_key_check` to return no rows for every completed world and replay.
Run `go test ./...` locally and report `go test -tags=legacy_undefined ./...` separately.

**Recommend opening only the rehearsed scenarios** if both players can continue unaided, the operator can recover safely and all privacy, world and exchange checks pass.
Otherwise identify the failed check and smallest corrective step.
A successful local run with exchange access pending is local readiness only.
Opening the beta is a separate owner decision.

## Keep broader play separate

Tell testers to stay on their side of the settlement boundary ([#95](https://github.com/mdhender/cairnage/issues/95), [#96](https://github.com/mdhender/cairnage/issues/96)), finish journeys within a report window ([#118](https://github.com/mdhender/cairnage/issues/118)) and expect no ford enforcement or toll collection ([#133](https://github.com/mdhender/cairnage/issues/133)).
Explain failed charting, temporary discoveries and training errors using [ORDERS.md](../ORDERS.md).

Before expanding play, seek separate decisions on settlement entry and exit with a round-trip test, later-day travel messages across report dates, and visible local IDs to replace the starting brief.
Defer combat, magic, dungeons, broader crime and diplomacy, quests and stories.

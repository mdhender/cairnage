We are starting Phase 3 of the Mysticora port in mdhender/cairnage.

Read AGENTS.md and SCHEMA.md before doing anything else.
They contain the project rules and decisions from previous sessions.

## Objective

Port the Mysticora game engine from VBA/Access/SQL Server to Go/SQLite.
Get a playable game into the hands of beta testers as soon as reasonably possible.

The working baseline is February 6, 2008.

The authoritative source is in:

    ../gae/reference/2008-02-06/

Use the extracted VBA, database definitions and related reference material.
Prefer the original source over previous attempts to port the game to Go.

## Current state

Phases 1, 2 and 2.1 are complete and pushed to main.
The current version is 0.4.0-alpha.

- Phase 1 implemented the SQLite database model.
- Phase 2 migrated the historical databases into a single SQLite database.
- Phase 2.1 recovered historical Game 10 player positions using an older SeaJay backup and synthetic player accounts.

The local cairnage.db contains 564 tables and 802,092 rows.
Game 10 is at module day 225, with eleven recovered positions, ten of which are active.

All 37 cached Game 10 character ownership assignments were confirmed against the original ownership calculation.
One additional assignment was identified but the historical cache was left unchanged.

Use Game 10 as the primary engine development and integration test world.

The database is a development snapshot assembled from multiple historical sources.
It is not a synchronized historical turn.
Do not spend time trying to make it one.

Work on disposable copies of cairnage.db.
Never modify the reference snapshot during engine development.
Never send email or other external communications from historical data.

Keep everything in one SQLite database using modernc.org/sqlite.
No CGO dependencies.

## Porting philosophy

Implement the engine as written.

Previous attempts at this port became bogged down trying to produce byte-identical results with the original.
Do not repeat that mistake.

We cannot run the original game on this machine.
Some components may be missing.
The original contains bugs and depends on undocumented Access behavior.

Our goal is faithful implementation of game mechanics, calculations, decisions and state transitions.

- If the original contains a defined bug, implement the bug and file a separate GitHub issue to fix it later.
- If the original would crash, preserve that failure as a panic in Go.
  Preserve explicitly handled errors as handled errors.
- If behavior is undefined or the implementation is missing, file an issue, make a good-faith interpretation of the intended behavior and continue.
- If a query depends on unspecified row ordering, choose a defensible explicit order.
  Do not attempt to reproduce undocumented Access behavior.
- Put tests whose expectations depend on unresolved behavior behind the legacy_undefined build tag, as described in AGENTS.md.
- Do not silently correct game balance, calculations, constants or rules.
- Do not allow uncertainty in one subsystem to block unrelated work.

Capture issues in mdhender/cairnage and assign them to @me.

## Phase 3 planning

Begin by investigating the actual execution flow of a simulation cycle.

Start with:

    vba/msim_main.txt
        Master_Process
        Simulation_Cycle_Main
        Simulation_Cycle_Preparation

Trace the calls through move compilation, beginning-of-day processing, order execution, end-of-day processing, report generation and persistence.

Identify the actual dependencies between subsystems, including global state, configuration, constants, random number generation, database operations and error handling.

Review the existing open GitHub issues.
Account for known database discrepancies where they affect engine implementation.

Produce a practical, ordered Phase 3 implementation plan.
Organize the work into small, independently testable batches that build toward running a complete simulation cycle.

Create GitHub issues for the implementation work, assigned to @me.
Include source references, scope, dependencies and acceptance criteria.
Group related routines into coherent issues rather than creating an issue for every VBA function.

Identify the shortest practical path to a beta-capable engine.
Distinguish features required for beta from work that can wait.

Do not spend the entire session planning.
Once the execution flow and initial dependencies are understood, begin implementing the first batch.

## Implementation

Favor straightforward, idiomatic Go that is easy to compare with the original VBA.

Preserve recognizable game terminology and make it easy to trace Go implementations back to their source routines.

Introduce abstractions only when the implemented code needs them.
Avoid speculative frameworks, generalized simulation systems and large collections of unimplemented interfaces.

Separate game mechanics from Access forms, progress windows and other presentation concerns.
Implement the underlying behavior needed by the engine without recreating the Access UI.

The GPU, which helps players write orders, is deferred until the engine is ready for beta testing.

Do not implement multiplayer hosting, multiple simultaneous game instances, production billing, email delivery or a replacement graphical interface.

Prefer a simple command-line interface for running and inspecting implemented engine operations when one becomes useful.

## Testing

Use local Go tests.

Write focused tests for game rules, calculations, state transitions, boundary conditions and failure behavior.

Use small, controlled fixtures for permanent tests.
Use disposable copies of the populated Game 10 database for integration testing and investigating real-world interactions.

The default test suite must not require private historical archives or the local cairnage.db file.

Verify meaningful database changes, not merely that a routine completes without crashing.

Do not require byte-identical reports, historical random sequences or comparison against a running Access installation.

Run:

    go test ./...
    CGO_ENABLED=0 go test ./...
    CGO_ENABLED=0 go vet ./...

Run legacy_undefined tests separately when applicable.

There is no GitHub CI.
Do not create Actions, subscribe to CI or wait for remote checks.

## Delivery

Work locally on main.

You are authorized to commit and push completed, tested implementation batches directly to main.
Follow the SemVer rules in AGENTS.md and update version.go for code changes.

Keep commits coherent and independently reviewable.
Reference the relevant GitHub issues and close them as their acceptance criteria are met.

Do not commit historical databases, private player information, credentials or generated migration exports.

At the end of the session, report:

- The Phase 3 implementation sequence and GitHub issues.
- What has been implemented and verified.
- What remains before the first complete simulation cycle.
- Any assumptions, known discrepancies or blockers.
- The recommended next implementation batch.

Work autonomously.
Make reasonable, reversible implementation decisions without waiting for approval.
Ask only when a decision has significant consequences for the game or cannot reasonably be inferred from the source.

The priority is steady progress toward a playable beta, not historical perfection.

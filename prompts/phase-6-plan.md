# Phase 6: Complete the order catalog for the beta

Give every catalog order a defined outcome before the beta opens.
Port the orders testers can use, and make combat, dungeon and criminal orders visible no-ops for this round.
Cairnage 0.28.2-alpha runs 35 of the 97 entries in `tfix_order`.
This phase handles the 36 orders that have a `myr_*` wrapper in the February 6, 2008 extraction.
The five without a wrapper, #176 to #180, stay unsupported until the owner decides after Batch 5.

Follow [AGENTS.md](../AGENTS.md) throughout.
Port as written, file each legacy bug and implement it anyway, and panic where the original reaches a `Stop`.
The only deliberate departures from the source are the no-ops in Batch 1 and the combat stub in Batch 4.
Keep player data, credentials and working databases out of Git.

## Why combat, dungeons and crimes become no-ops

`Combat_Main` (`msim_combat.txt:753`) hits an unconditional `Stop` right after checking its parameters, so any real fight would crash the day.
`ATK` never gets there, because `gol_attacker` is never filled (#107).
Dungeon encounters do reach it.
The criminal module was unfinished in 2008:

- `Kidnap`, `Free` and `Strip_Prisoner` start with `Stop`.
- Every completed `Steal`, `Assassinate`, `Spy`, `Capture`, `Rescue` and `Arrest` ends in `Closing_Sentence`, which starts with `Stop`.
- `Villain_Is_Caught` stops whenever the villain and target belong to different positions.
- `Escape` can succeed, but no prisoners can exist without the crashing orders.

A literal port would panic on almost every use, and replaying the day would panic again.
The owner chose no-ops for this round.

## Batch 1. No-op orders

Register these 15 orders so they compile with their catalog syntax:
`ATK`, `PLND`, `TACT`, `EXDU`, `EXID`, `ARR`, `ASS`, `CAPT`, `ESC`, `FREE`, `KIDN`, `RSC`, `SPY`, `STEL` and `STRP`.
Resolve and check the executor the way other orders do.
On execution, finish the order on its first attempt as unsuccessful, with one report line in English and German saying the order isn't available in this round.
Use no game time and charge the catalog line cost.
An order that fails the syntax or executor checks behaves like any other failed order.

File one issue that records the owner's decision, lists the 15 orders and cites the `Stop`s above.
Reference it from the code and tests.
Test one order from each group (combat, dungeon, crime): it compiles, runs without time, finishes unsuccessful, reports in both languages, and leaves the world unchanged apart from the order's status and cost.

## Batch 2. Order control

Port `REOR` and `REAO` (`msim_organizational_actions`) so players can withdraw queued orders by date range.
BETA.md forbids copying moves forward, and queued work keeps running.
Port `SEFG` (`Separate_Group`) to detach a subgroup.

Port `SPAC` (`morg_gamemaster: Special_Action`).
The order writes a row to `tdta_gamemaster_task`, waits until the GM marks the task complete, then bills the minutes spent.
Add a scriptable way for the GM to list open tasks and complete them with a result status and minutes, and document it in BETA.md.
Use the earlier Go port in `../gae` only as a reference.

Add the compiler controls `SU` (`myr_Set_Urgency`) and `LIST`.
Accept the 11 synonyms in `tfix_order_synonym`.
These batch changes touch the scheduler, so repeat the failed-day replay drill.

## Batch 3. Settings and duties

Port the shared `msim_set_parameter` module once, then `SETA`, `SETP`, `SETC` and `SETG`.
Port `ADTY` and `RDTY` (`msim_duty`).
Check the report-visible settings in a private report for each language.

## Batch 4. Social, information and quests

Port `BFR`, `CONV`, `SEDC`, `BRB` and `THRT` from `msim_character_actions_diplomatic`, `RVKN` from `msim_character_actions_information`, `SEND` from `msim_message`, and `QUQU` and `CLRW` from `msim_quest`.
`Bribery_Attempt` is shared with the criminal code; port it once here.
Reuse the money transfers `HIRE` already uses.

A failed `THRT` can provoke the target into attacking, which calls `Combat_Main`.
Replace `Combat_Main` with a stub that records "no fight happened" and returns the same result as the source's no-combat path in `Attack`.
File an issue for this departure from the source and test the provoked-attack path.
Give the town start at least one resident each order can target, and check each order from the town position.

## Batch 5. Magic

Port `CASP` and `CAIS` through the spell generator (`msim_magic_generator_*`).
The `Stop`s in `Spell_into_Effect`, `Apply_Spell_Effect_Atomic` and `Spell_Subtarget_Apply_Values` sit in error handlers between `Simulation_Warning` and `Resume`.
Panic only where the corresponding runtime error would occur, as with #54.
Before porting, confirm that the Game 10 world has the spell and aura data a seeded character needs.
If it doesn't, report that before writing code.
Keep continuous spell effects and magic equipment out of scope unless the wrappers require them.

## Sizes

Call-graph estimates over the 2008 extraction, in VBA lines not yet in the port.
They run a few hundred lines high per batch.

| Batch | Orders | New lines |
| ----- | ------ | --------- |
| 1     | 15 no-ops | under 100 |
| 2     | REOR, REAO, SEFG, SPAC, SU, LIST, synonyms | ~1,000 |
| 3     | SETA, SETP, SETC, SETG, ADTY, RDTY | ~1,300 |
| 4     | BFR, CONV, SEDC, BRB, THRT, RVKN, SEND, QUQU, CLRW | ~3,600 |
| 5     | CASP, CAIS | ~4,900 |

## Every batch

Register the batch's orders with tests in `go test ./...` for accepted and rejected syntax, one success, the handled failures and each reachable panic.
Put tests that depend on unresolved behavior behind `legacy_undefined` and link their issues.
File an issue for each legacy bug implemented.
Update [ORDERS.md](../ORDERS.md), including its version header, and the player handout in [BETA.md](../BETA.md).
Bump `version.go` and commit to `main` once the default suite passes.

Install a new engine only between turns.
The owner decides when the beta opens.
Batches 1 to 4 cover what the two current starts can use.

## After Batch 5

Report the state of the catalog and ask the owner to decide on #176 to #180.
Each issue names the kernel the missing wrapper would call.

# Phase 4: Adventuring parties and exploration

The goal is a noncombat offline beta in which two players can run parties for consecutive five-day turns using only their private reports and move files.
Start with group travel.
In the [Game 10 survey](phase-4-survey.md), 29 of 35 characters controlled by active positions belong to groups, but only solo characters can travel.

The starting point is 0.15.0-alpha.
[ORDERS.md](../ORDERS.md) lists 15 actions, six control entries and comments from the 97-entry catalog.
Measure progress by what players can accomplish across turns.
An order that compiles but cannot produce its intended outcome still needs a documented limitation.

## Port in this order

Each batch can span several commits.
Start each order at its wrapper in `morg_player_order_code.txt` under `../gae/reference/2008-02-06/vba/`.
Follow it through execution, state changes and reporting.
The source references below identify additional starting points.

### Batch 1. Move a party on foot

Continue [#78](https://github.com/mdhender/cairnage/issues/78) in `action_move.go` and `action_travel.go`.
Trace `Make_Travel_Group`, `Load_Group_Complex_Data`, `Speed_Calculation` and `Movement_Main` in `msim_movement.txt`.

1. First, move a group of two characters with different speeds across ordinary terrain using `MOV`.
   Check leadership, load, time charged to each member and the resulting group, body and soul locations.
2. Run `MOVT` to the same destination.
   Interrupt a multi-day journey, reopen the database and resume.
   Compare the remaining route, time and final state with an uninterrupted run.
3. Add soldier units and nested groups.
   Exercise a blocked step, a minimum-speed refusal and an order from another position.
   Check the source's failure costs and ensure nobody moves twice.

Rehearse with a character-only group and a mixed group on a disposable Game 10 copy.
Keep solo movement working.
Record the known later-day report limitation [#118](https://github.com/mdhender/cairnage/issues/118) separately from movement results.

### Batch 2. Extend routes and transport

Port road travel, rivers, fords, special connections and tolls, then mounts and travel-mode selection.
Follow `Move_to_Subarea`, `Transportation_Effect` and `Select_Travel_Modes` in `msim_movement.txt`.
Compare the same party on and off a road, with enough and too few mounts, and at a permitted and refused crossing.
Verify route, speed, charges and stopping location across a day boundary.

### Batch 3. Equip and supply the party

Extend `TRIT` under [#80](https://github.com/mdhender/cairnage/issues/80), starting with group stores.
Port `EQUP`, `DITM` and `CRIT` from `msim_character_actions.txt` and `msim_organizational_actions_transfer.txt`.
Follow an item from purchase through transfer and equipment selection into travel.
Verify quantities, condition, worn items, material consumption and time on both success and refusal.
Exercise `FOR` with soldiers so mixed parties can resupply.

### Batch 4. Give players enough information to write the next move

Use `morg_player_report_generate_all.txt` and the existing private text reports.
Include visible members, leaders, soldiers, carried and worn items, travel and combat equipment, skills, money, provisions and current location.
Respect the position's visibility settings and the source's limits on detail.

**First playtest:** have two players use their reports to identify actors and items, equip a party, travel and resupply.
Reopen the resulting world and submit another move without looking up IDs or balances in SQLite.
Check that neither report exposes the other position's private holdings or credentials.

### Batch 5. Discover and examine the world

Port `FIND`, `CHRT`, `EXAI`, `EXAB` and `EXAH` from `msim_find.txt`, `msim_chart.txt` and `msim_character_actions_examine.txt`.
Reuse movement sightings and `CHAT` discovery where the source does.
Compare a visible target with a hidden or absent one.
Check what the player learns, what persists after restart and what a second position can see.
Account for [#105](https://github.com/mdhender/cairnage/issues/105) when testing saved knowledge.

### Batch 6. Enter buildings and visit local services

Port `ENTB`, `EXIB`, `VBUI` and `VTAV`, starting with `msim_enter_building.txt`.
Test access, refusal, charges, time, location and information gained.
Prepare separate outdoor and settlement starts before the rehearsal: `ENTH` and `EXIH` currently fail in the source ([#95](https://github.com/mdhender/cairnage/issues/95)).
Do not bypass those checks or count a prepared start as a successful settlement crossing.

### Batch 7. Recruit and reorganize

Continue [#79](https://github.com/mdhender/cairnage/issues/79) and [#103](https://github.com/mdhender/cairnage/issues/103).
Port `HIRE` and `DISM` from the diplomatic actions, then `APLD`, `DGRP` and `SWPG` from the organizational actions.
Recruit a follower, change leaders, move a subgroup and dissolve a group.
Verify payment, loyalty, membership, location and who can issue the next order.
Test refusal and attempts to control another position's party.

### Batch 8. Train characters and treat wounds

Port `TRN` and `TEAC` from `msim_character_actions_training.txt`.
Compare effective and ineffective instruction and verify teacher and pupil time, skill gains and completion across days.
Port `TRWO` separately from `msim_character_actions_healing.txt`: it treats wounds.
Check treatment costs and effects before ordinary day-end recovery runs.

### Batch 9. Let players plan conditional turns

Extend the compiler and scheduler beyond the existing `IF` / `ORSU` / `THEN` path.
Follow `morg_player_expression_code.txt` and `morg_player_order_compilation.txt` for `HASI`, `HAST`, `HASA`, `INBU`, `INGR`, `INHA`, `INSA`, `ISFO`, `NOT`, `AND`, `OR` and `XOR`.
Preserve numeric results, precedence and label resolution.
Test a condition whose result changes after an earlier order, a skipped action, a retry after restart and malformed input.

### Batch 10. Rehearse consecutive five-day turns

Extend `TestOfflineTwoPositions` with a five-day scenario and repeat it through `cmd/simulate` on a prepared Game 10 copy.
Use synthetic credentials and a fresh output directory for each run.
Follow the [restart instructions](../ORDERS.md#rehearsal-and-restart).

1. Give both positions initial reports.
   Have one organize, equip, travel, forage and chart.
   Have the other earn money, trade, visit a building and recruit.
2. Use the completed `world.db` and fresh moves based only on the reports.
   Exercise discovery, training and a conditional follow-up.
   Include a refused order and an unauthorized command.
   Run through the next report date for both positions.
3. Replay a checkpoint with its saved moves.
   Check durable state, queued orders, failure costs, report recipients and database integrity.
   Record any manual intervention or missing information that prevented the next move.

## Completion and beta decision

Follow [AGENTS.md](../AGENTS.md) for every batch.
Use controlled fixtures for boundary cases and disposable copies for integration.
Never modify `cairnage.db`, send historical communications or commit private data.
Update `ORDERS.md` with usable examples and unsupported variants.
Run `go test ./...` locally and report `go test -tags=legacy_undefined ./...` separately.
Require `PRAGMA integrity_check` to return `ok` and `PRAGMA foreign_key_check` to return no rows after rehearsal.

Keep porting while recording legacy defects separately.
Preserve defined failures, including panics, and document assumptions for missing behavior in assigned issues.
Defer combat ([#107](https://github.com/mdhender/cairnage/issues/107)), magic, dungeon adventures, broader crime and diplomacy, quests, stories and the GPU.

At the end, list which scenarios players completed unaided, which require prepared starts and which remain blocked.
Recommend a limited beta only for scenarios that both players can continue without database edits.
If settlement access or missing journey reports prevent play, identify the smallest fixes for a separate beta-readiness decision.

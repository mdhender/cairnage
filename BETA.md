# Run a supervised Perditia turn

Use Game 10 and two synthetic positions only.
Keep one GM in charge.
Do not open enrollment or publish externally without owner approval.

## Start a fresh game

From the repository root, use a new private directory.
Keep the imported world and clean snapshot `games/perditia/start.db` read-only.

```sh
umask 077
run=games/perditia/trial
mkdir "$run" && go run ./cmd/seed -source games/perditia/start.db \
  -positions cmd/seed/example.json -out "$run/seed"
```

Use a fresh Exchange game with fixed holders for positions 21 and 22.
The first turn has label `226` and no orders.
Open and lock it, then pull an empty inbox.
Run one day from `seed/world.db` and inspect and publish as below.
Give each holder only their own `seed/position-N.txt` template and brief: [21 outdoors](cmd/seed/outdoors.txt) or [22 in town](cmd/seed/town.txt).
Send these privately, separately from the report archive.
Never reuse a different seed's template.

## Collect orders and run five days

Announce the report day and a UTC cutoff before opening.
Use labels 231, 236 and 241 in order.
At cutoff check the submission list, record missing positions and lock.
Use the final replacement only.
Stop for a late, ambiguous or misassigned upload.
A missing move gets no file; existing queued work can still run.
Never copy a previous move forward.

For a disposable local Exchange, use the `perditia` game and synthetic holders described in [exchange.py](tools/exchange.py).
Set `PBEM_LOCAL_TOKEN` privately and set `db`, `port` and `turn` to that server's database, loopback port and locked turn ID.
The ID is not the day.
For setup use `day=226`, `previous=seed`, `days=1`.
For the first order turn:

```sh
day=231 previous=226 days=5
exchange() {
  python3 tools/exchange.py "$@" --db "$db" --port "$port" --turn "$turn" --day "$day"
}
exchange pull "$run/inbox$day" &&
go run ./cmd/simulate -game 10 -source "$run/$previous/world.db" \
  -days "$days" -inbox "$run/inbox$day" -out "$run/$day"
```

Wait for a successful exit before opening SQLite.
Even a reader can block a write.
Keep the locked inbox and checkpoints private.

## Inspect before staging

```sh
sqlite3 -readonly "$run/$day/world.db" <<'SQL'
PRAGMA integrity_check;
PRAGMA foreign_key_check;
SELECT dl_current_module_date,db_current_module_date_updated,fi_simulation_status
FROM tkey_Mystic_Realms_game WHERE id_game=10;
SELECT dl_module_day,ds_procedure,ds_entry_text FROM tdta_simulation_log WHERE db_error;
SELECT fi_position,fi_order,fi_order_execution_status,dd_line_cost,dl_retries_left
FROM tdta_order_to_be_executed ORDER BY id_order_to_be_executed;
SQL
```

Require `ok`, no foreign key rows and the expected day followed by `1|0`.
Stop on any warning.
Compare with the previous world and investigate each new entry, including the [known search warning](https://github.com/mdhender/cairnage/issues/105).
Reconcile submissions, charges, refusals and retries with both reports.

Require exactly `position-21.txt` and `position-22.txt` for the report date.
Read each header, compiler feedback, events and holdings.
Withhold both on a wrong recipient, exposed login, unmasked header, another player's private information or unresolved discrepancy.
Quarantine the run and notify the owner privately.
Never stage a database, inbox, template or checkpoint.

```sh
reports="$run/$day/cycle-$days/reports"
exchange stage "$reports"
```

Confirm two private files, no shared files and unchanged holders.
Then run `exchange publish "$reports"` separately.
Check each player can download their exact report and cannot download the other's.
If interrupted, inspect the server state before retrying.
Record the day, recipients, results and interventions without private text.
Only then use this completed `world.db` as the next source, with a new turn ID, inbox and output directory.

## Answer special actions

A `special_action` order files a task for the GM and waits for the answer.
The simulator refuses to start a day while any task is open, so a special action given on day 231 stops the turn with `unfinished gamemaster tasks` before day 232.
That failure happens before the day's checkpoint, so the stopped world holds a completed day 231 and the open task.
Withhold all output, then list the tasks:

```sh
go run ./cmd/gm -db "$run/$day/world.db" -game 10 tasks
```

Each task shows the position, the acting character, its time left, the player's language and the request.
The position line always says `#1` (#188); use the task's `position` field instead.
Decide the outcome and complete the task with status 5 (failed), 6 (half successful) or 7 (successful) and the minutes you spent:

```sh
go run ./cmd/gm -db "$run/$day/world.db" -game 10 complete -task 8 -status 7 -minutes 15 \
  -text "From the watchtower you see smoke rising to the south."
```

`-text` and `-german` are optional and private to that position; one text serves both languages when the other is missing.
The order finishes on the next simulated day and uses the rest of that character's day.
Special actions aren't billed (#189).
Resume the remaining days from the stopped world into a new directory, without an inbox:

```sh
go run ./cmd/simulate -game 10 -source "$run/$day/world.db" \
  -days "$remaining" -out "$run/$day-gm1"
```

Inspect the resumed world as usual.
Expect one `Simulation cycle N was unsuccessful` entry for the stop; stop on anything else.
Stage the last resumed cycle's reports.
Run `gm tasks` on every reviewed world before the next turn starts from it.

## Recover a failed day

Withhold all output.
Follow the [day 232 replay commands](ORDERS.md#recover-a-failed-day-without-repeating-moves) using the failed cycle's `before.db` and matching `moves/`.
Replay one day into a new directory and check the world again.
Resume the remaining days without resubmitting compiled moves.
Inspect the last resumed cycle's reports and use the resumed world.
If preparation failed before the checkpoint and moves were complete, rerun the whole turn from the previous reviewed world and original locked inbox in a fresh directory.
Never resume the partial world.

## Development Exchange only

`python3 tools/exchange_dev.py status 226` checks `cd` on `pbem.pbbgaming.com` using a mode-0600 `.env.agents.local` based on [.env.agents.example](.env.agents.example).
This adapter is pinned to `games/perditia/batch5` and its original sequence.
**Never attach a fresh seed to published turns.**

For an approved continuation, use that directory as `run`.
Create `orders-DAY/` with both matching `position-N.txt` moves.
Run `python3 tools/exchange_dev.py ACTION DAY` separately for `open`, `submit`, `lock`, `pull`.
Check receipts before lock.
This synthetic adapter submits both accounts; stop if one is missing.
Simulate as above with `-inbox "$run/orders-$day/inbox"`.
After inspection use `stage`, then `publish`, then `verify`.
Stop on any mismatch.
A recovered directory outside the adapter's expected path needs separate review before staging.

## Local rehearsal, December 28, 2026

The disposable PBeM server delivered exactly one report each to positions 21 and 22 on all four dates.
All eight downloads matched and all eight cross-player requests returned 403.
All six move files arrived unchanged with zero syntax errors.
Each completed world passed both SQLite checks.

| Day | Outdoor party | Town character |
| --- | ------------- | -------------- |
| 226 | Checked travel gear and eastward route | Checked funds and supplies |
| 231 | Equipped, moved east, foraged and formed a group | Earned money, bought timber and failed to secure a longer school visit |
| 236 | Returned west using the reported group ID and rested on success | Found the school, failed to recruit and gained XP despite a training error |
| 241 | Foraged as a group and moved east | Training delayed the timber sale one day. The sale and odd jobs paid out. |

Reviewed `Find_Main` type mismatches on days 229, 232 and 233 (#105).
No other warnings appeared.
A lock during day 231 preparation required a restart from day 226 with byte-identical moves.
A separate [recovery drill](tools/rehearse.py) matched day 232 against a control and resumed without duplicate charges.
A day 242 probe on a copy confirmed both follow-ups: return west and buy food.
Keep day 241 as the continuation world for this local run.

**Hold external opening.**
These were simulated players.
The live `cd` game already published days 226 and 231 from another seed.
Use a separate fresh Exchange game for the full live rehearsal or explicitly limit a continuation to the original `cd` world.

## Player handout

Check your position and day.
Keep your template's first and last lines and put [orders](ORDERS.md) between them.
Upload one plain-text `orders.txt` to your position before the GM's cutoff.
Never put your Exchange password in it.
Check the upload acknowledgment.
Download only your report and tell the GM privately if it looks wrong.

Read **Orders and events** for refusals, then **Your world** and **Party details** for IDs, supplies and skills.
Order the group to travel once you join it.
A refused hire gives you no new character to command.
Odd jobs can be refused.
Check XP even when training reports an error.

Stay outdoors or stay in town: crossing the boundary fails (#95, #96).
Finish trips within five days because later travel messages can disappear (#118).
Fords and tolls are not enforced (#133).
Charting fails (#151), and searches may need repeating (#105).
Attacks, tactics, plunder, dungeons and crimes don't run this round: they cost their lines and report that they aren't available (#181).
Spells don't run either: `cast_spell` and `cast_item_spell` cost their lines and report the same (#207).
Warrants, soldier unit orders and calls to arms don't run either (#176 to #180).
Each start has two units of men-at-arms in their own group with about two months of food, and an empty second group beside them.
Your brief names them; `split_soldier_unit`, `transfer_soldier_unit` and `combine_soldier_units` on them report that they aren't available.
Keep your starting brief for local targets.

Queued orders keep running until you revoke them.
`revoke_orders` cancels orders dated before today for every character of your position, not just the one you name (#183); give dates to narrow it.
`revoke_all_orders` cancels your earlier queued orders and leaves later ones alone (#185).
A `special_action` describes something no other order covers; the GM answers it between days, and your report carries the result.
`set_position_parameter(6,1)` switches your reports to German, starting with that day's report, and `(6,0)` back to English.
`set_character_parameter` and `set_group_parameter` take pairs of a field number and a value; use `True` or `False`, not `$YES`, and see [ORDERS.md](ORDERS.md) for the numbers.
A rejected value keeps the old setting but is reported as its opposite (#191).
`set_account_parameter` never changes anything (#195); ask the GM instead.
`assign_duty` always fails (#95), and `relieve_duty` only works for a character when you name the current duty (#197, #199).
`send_message` delivers a letter to a character, building or group, usually a day or more later; a seal works whenever its character is with the writer (#201).
`befriend`, `convince`, `seduce`, `bribe`, `threaten`, `reveal_knowledge`, `query_quest` and `claim_reward` always fail at the search for the target (#95, #203); use `chat` and `hire` to deal with people instead.

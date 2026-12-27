# Offline orders

The February 2008 `tfix_order` catalog has 97 entries. Cairnage 0.14.0-alpha runs three actions, recognizes six control entries and strips comments. The other 87 entries are unavailable. This is a limited two-position rehearsal, not a general-purpose turn processor.

## Move files

Use one private `.txt` file per position in the inbox. The first line is `begin_Mys(game, position, login, account, password)` and the last is `end_Mys()`. Keep credentials, inboxes, databases and reports out of Git. The compiler reads UTF-8 or Windows-1252 and removes everything after `;` (COMM), even inside quotes.

The examples below use synthetic character IDs. Use the IDs in your own position report. A line marked `OK` compiled successfully. Look under **Orders and events** for the result. An unsupported order or option incurs the game's syntax penalty and does not enter the queue. An accepted order can still fail when the engine checks the actor or location.

| Action | Example | Effect and limits |
| --- | --- | --- |
| `REST` / `ruhe` | `rest("c#21", 0.5)` | Recover freshness. Accepts characters, groups and soldier units. Days default to one. The source does not deduct the requested time ([#38](https://github.com/mdhender/cairnage/issues/38)). |
| `MOV` / `bewege` | `move("c#24", "3")` | Walk one step east. Directions run clockwise from 1 north through 8 northwest. Each half uses its own terrain and speed. A blocked crossing can charge the first half and leave the walker at the border. Sightings are private and charting can be inaccurate ([#83](https://github.com/mdhender/cairnage/issues/83)). |
| `ODDJ` / `Gelegenheitsarbeiten` | `odd_jobs("c#21", 1)` | Seek legal work directly inside a settlement. The optional days value is a preparation threshold, not a cap. The order accumulates available time until it reaches that threshold. Successful work pays into inventory and uses today's remaining time. Local law, ability, population, class and luck affect the outcome ([#84](https://github.com/mdhender/cairnage/issues/84)). |

`MOV` requires an adult solo walker at an area center, without equipment, possessions, duties, mutations or another travel mode. Both areas must be ordinary open land without roads, rivers, coasts or special connections. The step must fit the remaining day. Equipped outdoor characters in the recovered Game 10 snapshot need broader travel support. `ODDJ` excludes illegal work and optional flags. Some classes normally attempt criminal work even without the illegal flag.

`BMYS` and `EMYS` delimit the move. `SD` changes the default day with `set_date(1)`. `IF`, `ORSU` and `THEN` support a condition such as `if order_successful("walk") then rest("c#24")` referring to a line labeled `walk: move("c#24", "3")`. The first quoted non-date argument starts the runtime arguments. Before it, actions take optional date offset and retry count; REST and ODDJ also take a repeat count. Each action costs one line per scheduled execution in the recovered catalog. Game 10 charges 0.1 lines per syntax error.

## Rehearsal and restart

`go test . -run '^TestOfflineTwoPositions$' -count=1` creates a disposable world with daily turns. One player works while another walks east. The test reopens the world for new orders, checks an attempt to command the other player's character, and verifies private reports and database integrity.

For a local run, use `go run ./cmd/simulate -source cairnage.db -game 10 -inbox .cairnage-moves -out .cairnage-turn1`. Each run requires a new output directory. Use the completed `world.db` as the next source and supply a fresh inbox. To replay a failed day, pair that cycle's `before.db` with its `moves/` instead. The simulator never delivers reports. Game 10 uses five-day move and report cycles. After the first report, a move on day 231 can delay that player's next report until day 235.

## Unavailable catalog entries

| Family | Codes |
| --- | --- |
| [Travel and access](https://github.com/mdhender/cairnage/issues/78) | ENTB ENTH EXDU EXIB EXID EXIH MOVT VBUI VTAV |
| [Groups and units](https://github.com/mdhender/cairnage/issues/79) | ADTY APLD CALL CGRP COSO DGRP DISM HIRE JOGR LEGR RDTY SEFG SPSO SWPG TRSO |
| [Supplies and possessions](https://github.com/mdhender/cairnage/issues/80) | CRIT DITM EQUP FOR TRIT |
| [Trade](https://github.com/mdhender/cairnage/issues/81) | BUY MARK SELL |
| [Encounters](https://github.com/mdhender/cairnage/issues/82) | ARR ASS ATK BFR BRB CAPT CHAT CONV CWAR ESC FREE KIDN PLND RSC SEDC SPY STEL STRP TACT THRT |
| [Magic, pending spell guards](https://github.com/mdhender/cairnage/issues/4) | CAIS CASP |
| Knowledge, quests and training | CHRT CLRW EXAB EXAH EXAI FIND QUQU RVKN TEAC TRN TRWO |
| Expressions | AND HASA HASI HAST INBU INGR INHA INSA ISFO NOT OR XOR |
| Settings, communication and other commands | LIST REAO REOR SEND SETA SETC SETG SETP SPAC SU |

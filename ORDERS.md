# Offline orders

The February 2008 `tfix_order` catalog has 97 entries.
Cairnage 0.24.1-alpha handles 35 actions, recognizes 18 control and expression entries and strips comments.
The other 43 entries are unavailable.
This is a limited offline rehearsal, not a general-purpose turn processor.

## Move files

Use one private `.txt` file per position in the inbox.
The first line is `begin_Mys(game, position, login, account, password)` and the last is `end_Mys()`.
Keep credentials, inboxes, databases and reports out of Git.
The compiler reads UTF-8 or Windows-1252 and removes everything after `;` (COMM), even inside quotes.

The examples below use synthetic character IDs.
Use the IDs in your own position report.
A line marked `OK` compiled successfully.
Look under **Orders and events** for the result.
An unsupported order or option incurs the game's syntax penalty and does not enter the queue.
An accepted order can still fail when the engine checks the actor or location.

| Action (EN) | Action (DE)             | Example | Effect and limits |
| ----------- | ----------------------- | ------- | ----------------- |
| `REST`      | `ruhe`                  | `rest("c#21", 0.5)` | Recover freshness. Accepts characters, groups and soldier units. Days default to one. The source does not deduct the requested time ([#38](https://github.com/mdhender/cairnage/issues/38)). |
| `TRN`       | `trainiere`             | `train("c#21", "sk#2", , 2)` | Spend two days practicing adventuring. Leave the teacher blank for self-study. The character needs at least 100 experience points in the skill. |
| `TEAC`      | `lehre`                 | `teach("c#24", "sk#2", 2, 3, 1, "c#21")` | Offer two days of lessons at 3 per day, with one place reserved for character 21. The teacher spends the day even if nobody learns. Named instruction fails before payment ([#171](https://github.com/mdhender/cairnage/issues/171)). |
| `TRWO`      | `behandle_Wunden`       | `treat_wounds("c#21", "c#24", 0.5)` | Attempt to treat a character or group. The original location check fails before first aid, even in the same place. No time, health or experience changes from treatment ([#168](https://github.com/mdhender/cairnage/issues/168)). |
| `MOV`       | `bewege`                | `move("c#24", "33")` | Follow compass steps, 1 north clockwise through 8 northwest, over as many days as needed. Each day uses at most one travel day and returns unused hours. The order stays active (status 4) until arrival or a stop at the map edge, a bad step, a blocked route or a refused crossing. The optional minimum speed applies at area borders. Sightings are private and charting can be inaccurate ([#83](https://github.com/mdhender/cairnage/issues/83)). |
| `MOVT`      | `bewege_zu`             | `move_to("c#24", "18/17")` | Travel in a straight line to coordinates (`x/y` or `map/x/y`) or to your own character, group or soldier unit, using the same options as `MOV`. Already there: no time is used. Settlements, buildings, dungeons, estates and other positions' objects are not supported as targets. |
| `ENTH`      | `betrete_Stadt`         | `enter_habitation("g#31", "Porta")` | Enter a settlement from the surrounding area, as a character or group. A bug in the original makes every attempt fail after the location and status checks, with no time used and no movement ([#95](https://github.com/mdhender/cairnage/issues/95)). The options are accepted but have no effect. |
| `EXIH`      | `verlasse_Stadt`        | `exit_habitation("g#31")` | Leave the current settlement. Same limitation as `ENTH` ([#95](https://github.com/mdhender/cairnage/issues/95), [#96](https://github.com/mdhender/cairnage/issues/96)). |
| `ENTB`      | `betrete_Gebäude`       | `enter_building("c#21", "b#7")` | Enter an owned or allied building or public lodging. Other public buildings offer a visit without moving the visitor inside. A failed search or refusal can cost time. |
| `EXIB`      | `verlasse_Gebäude`      | `exit_building("c#21")` | Leave for the surrounding area or settlement. Supply a building as the second argument to leave only that building. Estate exits can fail after charging time ([#155](https://github.com/mdhender/cairnage/issues/155)). |
| `VBUI`      | `besuche_Gebäude`       | `visit_building("c#21", "b#7")` | Direct visits fail the original location check before any service or fee ([#95](https://github.com/mdhender/cairnage/issues/95)). Use `ENTB` for public services. |
| `VTAV`      | `besuche_Tavernen`      | `visit_taverns("c#24", , 0.25, 1, 0, 2)` | Visit local taverns for a quarter day with urgency and listen for rumors up to significance 2. Leave the tavern blank. A named tavern fails, and the spending limit is ignored even when zero ([#153](https://github.com/mdhender/cairnage/issues/153)). |
| `CGRP`      | `erschaffe_Gruppe`      | `create_group("c#21", "Scouts")` | Found a group at the character's location, with a generated name if none is given. If the character stands directly there, they become its leader. The report shows a stray `<#4+ID>` ([#99](https://github.com/mdhender/cairnage/issues/99)). Explicit locations, names over 70 characters and spots away from the area center are not supported ([#103](https://github.com/mdhender/cairnage/issues/103)). |
| `HIRE`      | `heuer_an`              | `hire("c#21", "c#24", 1, 1, 60)` | Offer an existing character 60 per month. After the target come preparation days, urgency and monthly pay. Give a positive amount. A gift can cost money even on refusal. |
| `DISM`      | `entlasse`              | `dismiss("c#21", "c#24", 0)` | Release a direct follower at the same place without waiting a day to prepare. Group membership, loyalty and the wage record remain. |
| `JOGR`      | `trete_Gruppe_bei`      | `join_group("c#21", "g#31")` | Join a group at the same place, by name or ID. A group of another position accepts you only if you are military allies or it allows transfers. Add `, 0, 1` for a nonurgent bid to lead. Joining can succeed even if the bid fails. Hidden groups, other parts of the area, fleets and spirit space are not supported ([#103](https://github.com/mdhender/cairnage/issues/103)). |
| `APLD`      | `bestimme_Anführer`     | `appoint_leader("g#31", "c#24", 0)` | Propose a new leader. The last argument sets urgency. The incumbent can refuse or quit, and the group can vote to keep even a departed leader ([#162](https://github.com/mdhender/cairnage/issues/162)). |
| `SWPG`      | `wechsle_Obergruppe`    | `switch_parent_group("g#34", "g#31")` | Attach a top-level group to a parent. Allow more than ten work minutes per direct character or soldier. A group already under a parent cannot switch again. |
| `DGRP`      | `löse_Gruppe_auf`       | `dissolve_group("g#34")` | Dissolve an empty group you still command. People, soldiers or direct stores prevent dissolution. Empty subgroups and their stores disappear too ([#166](https://github.com/mdhender/cairnage/issues/166)). |
| `LEGR`      | `verlasse_Gruppe`       | `leave_group("c#21")` | Leave the current group, or the named one, and stay where it is. A departing leader hands on the leadership; the last one out leaves an empty group. The original's loyalty check never runs ([#97](https://github.com/mdhender/cairnage/issues/97)). |
| `FOR`       | `sammle_Nahrung`        | `forage("g#31", 1)` | A character or group outside settlements, buildings and dungeons hunts for the given days. Soldiers in the group and its direct subgroups participate. Followers may refuse. Optional flags: urgent, fields, legal game only. Yield depends on skill, fertility, timber, season and wilderness. Each hunt lowers fertility. Direct soldier orders, water, large fields and magic tools are not supported. |
| `TRIT`      | `übergebe_Gegenstand`   | `transfer_item("g#31", "c#21", 0, 1, "horse")` | Transfer between your characters and groups at the same place. After the urgent flag, give amount and item pairs. A negative amount gives that fraction of the holding. The search costs five minutes. The engine checks for ten minutes per item type without deducting them ([#121](https://github.com/mdhender/cairnage/issues/121)). Loyalty can prevent a transfer. Repeated items and continuous spell effects are unsupported. |
| `EQUP`      | `ausrüste`              | `equip("c#21", 0, 0, 0, 0, 0, "horse")` | Select an existing travel (0) or combat (1) set. To replace its contents, list clinch, melee, secondary melee and ranged weapons, then mount and worn items. Use 0 for empty slots. Edits persist even if there is too little time to switch. Missing sets fail ([#140](https://github.com/mdhender/cairnage/issues/140)). Magic effects are inactive. |
| `DITM`      | `zerstöre_Gegenstand`   | `destroy_item("g#31", 1, "dagger")` | Destroy items carried by a character or held in group stores. Use -1 for the full stack. Protected items remain. No time is deducted. Even partial destruction can produce broken replacements for the entire stack ([#146](https://github.com/mdhender/cairnage/issues/146)). Removing active spell effects is unsupported. |
| `CRIT`      | `fertige_Gegenstand`    | `craft_item("c#21", 1, "Salt", 1, 2)` | Request an amount and item, optionally followed by days and recipe variation. The original first looks up variation zero, so ordinary recipes fail even with supplies ([#138](https://github.com/mdhender/cairnage/issues/138)). Groups with soldiers, encumbrance-dependent skills and breakable magic items are unsupported. |
| `MARK`      | `Marktpreise`           | `market_prices("g#31")` | Note the local market's supply and a share of its prices. Exactness grows with trading skill; low exactness can show values as 0 ([#104](https://github.com/mdhender/cairnage/issues/104)). |
| `BUY`       | `kaufe`                 | `buy("g#31", 10, "timber", 2)` | Buy in the local market with pairs of amount and item, each with an optional maximum price. Trading skill lowers prices. Running out of stock reads as running out of money ([#87](https://github.com/mdhender/cairnage/issues/87)). Estate food, buying from inside buildings and enchanted items are not supported. |
| `SELL`      | `verkaufe`              | `sell("c#21", -1, "longsword", 5)` | Sell to the local market, with -1 for everything and an optional minimum price. Limited by storage and the merchants' cash. A completed sale reports half success ([#90](https://github.com/mdhender/cairnage/issues/90)); if the merchants run out of cash the seller gets nothing ([#89](https://github.com/mdhender/cairnage/issues/89)). Travelers cannot sell. |
| `CHAT`      | `rede_mit`              | `chat("c#21", "c#24", 0)` | Talk with a character in the same settlement, building, dungeon or part of an area. Preparation days default to one; use 0 to talk the same day. You must find a hidden target first. With a shared language you learn the target's deeds and perhaps background, and the target's player gets a report. Locals, keywords, characters of your own position or information alliance, and rumors or stories are not supported. |
| `FIND`      | `finde`                 | `find("g#31", "b#7", 0, 1, 0, 1)` | Search as a character or group for a settlement, building, dungeon, group, character or soldier unit. After preparation days (default 1), the flags allow searching inside settlements, dungeons and buildings respectively. All default to yes. This example skips dungeon interiors. A soldier executor compiles but cannot act ([#152](https://github.com/mdhender/cairnage/issues/152)). |
| `CHRT`      | `kartografiere`         | `chart("c#21", 0)` | The original passes an empty location and rejects the order before recording sightings ([#151](https://github.com/mdhender/cairnage/issues/151)). Movement can still produce sightings. |
| `EXAI`      | `untersuche_Gegenstand` | `examine_item("c#21", "ruby", 0)` | Examine an item carried by the character or their immediate group. Use 0 for appearance only. Omit it for details that depend on skill and time. Appraisals can be misleading and the last step can overrun the available time ([#149](https://github.com/mdhender/cairnage/issues/149), [#150](https://github.com/mdhender/cairnage/issues/150)). |
| `EXAB`      | `untersuche_Gebäude`    | `examine_building("g#31", "b#7")` | The original fails its location check even for a visible building ([#95](https://github.com/mdhender/cairnage/issues/95)). Omitting the target inside a building also fails ([#148](https://github.com/mdhender/cairnage/issues/148)). |
| `EXAH`      | `untersuche_Stadt`      | `examine_habitation("c#21")` | Defaults to the enclosing settlement. The same location check blocks the description and sightings ([#95](https://github.com/mdhender/cairnage/issues/95)). |

`ODDJ` excludes illegal work and optional flags.
Some classes normally attempt criminal work even without the illegal flag.
`ATK` stays unavailable: in the original every attack ends without combat ([#107](https://github.com/mdhender/cairnage/issues/107)).

`BMYS` and `EMYS` delimit the move.
`SD` changes the default day with `set_date(1)`.
The first quoted non-date argument starts the runtime arguments.
Before it, actions take optional date offset and retry count; REST, TRN, TEAC, TRWO, ODDJ, VBUI and VTAV also take a repeat count.
Each action costs one line per scheduled execution in the recovered catalog.
Game 10 charges 0.1 lines per syntax error.

## Conditional orders

The scheduler checks `IF` when the order comes up, using the results of earlier actions.
If the condition is false, the action stays queued without spending a retry.
The scheduler checks it again on the next eligible day, including after a restart.

```text
walk: move("c#24", "3")
if ORSU("walk") and HAST("c#24") >= 0.25 then rest("c#24", 0.25)
if ISFO("c#25") and not INGR("c#25", "g#31") then join_group("c#25", "g#31")
```

| Expression              | Result |
| ----------------------- | ------ |
| `ORSU("walk")`          | Success or half-success of the labeled order. Add `,$NO` before `)` to require full success. Labels can point forward or backward within this move only. A forward reference does not change execution order. |
| `HASI("c#24", 1)`       | Amount of item 1 held directly by your character, group or building. A group's stores exclude members' personal items. |
| `HAST("g#31")`          | Days left for your character, group or soldier unit. A group gets the least time remaining among its members. |
| `HASA("c#24")`          | Current ableness. For groups, the original divides by group size after each member, so two fully able characters return 0.75 ([#172](https://github.com/mdhender/cairnage/issues/172)). |
| `INGR("c#24", "g#31")`  | Direct membership only. A subgroup member does not count as a direct member of its parent. |
| `INBU("c#24", "b#7")`   | Inside the building, looking through groups by default. A third argument of `$NO` requires direct entry. |
| `INHA("c#24", "h#5")`   | Inside the settlement. The third and fourth arguments independently allow looking through groups and buildings. Both default to `$YES`. |
| `INSA("c#24", "1/3/8")` | Two distinct objects in the same map square. Use objects you control or coordinates (`map/x/y` or `x/y` on the default map). |
| `ISFO("c#25")`          | The character belongs to your position, including your main character. |

`HASI`, `HAST` and `HASA` return nonnegative numbers rounded to three decimal places.
A number alone passes if nonzero.
Use `=`, `<>`, `<`, `<=`, `>` or `>=` before combining numeric tests.
Comparisons bind first, then `NOT`, `AND`, `OR` and `XOR`.
Parentheses override that order.
Use literal arguments only.
Nested calls inside arguments and arbitrary formulas are unsupported.
Each test except `ORSU` costs one line.
When `ORSU` refers to a label, the compiler counts the other tests twice, even retaining one charge if the label is missing ([#173](https://github.com/mdhender/cairnage/issues/173)).

## Write the next move from your report

Find the group's location and leader in **Your world**.
Follow any parent group to the outer group.
In **Party details**, `g#31 member c#21` places character 21 in group 31.
A roster entry alone gives no authority to order that character.
Group and character display settings are independent.
Roster health and the unwounded share of a soldier unit are estimates in quarters.

Check `c#21 item` for personal gear and `g#31 item` for shared stores.
Money lines give the value per coin and the quantity held.
Look for `provisions` before deciding whether to hunt.
The original rounds quantities to three significant digits and can report stacks of 1,000 or more as zero ([#104](https://github.com/mdhender/cairnage/issues/104)).
Skill lines show rounded effective levels and omit forgotten skills.

For example, if `c#21 item #8 cloak` appears and the travel set exists, use `equip("c#21", 0, 0, 0, 0, 0, 0, "#8")` to replace that set with just the cloak.
Use `0` for travel or `1` for combat, regardless of the set ID.
The `(current)` marker identifies the active set.
A set lists selected gear, so check that the character actually carries it.
Follow with `move("g#31", "3")`.
After arrival outdoors, use `forage("g#31", 1)` in the next move and check group stores again.

## Recruit and reorganize

Choose an independent character at your location.
`HIRE` can take the whole day.
Check the next report for control before issuing `join_group("c#24", "g#31")`.
Hiring pays an advance from available funds without moving the recruit.
A partial success can leave the character independent.
An omitted offer fails.
An already controlled target or a zero offer can trigger a handled error ([#163](https://github.com/mdhender/cairnage/issues/163)).
Generating a new recruit by class, recruiting someone with followers, walking to another subarea and retaliation by rumor, arrest or combat are unsupported.

Check the leader after `APLD`.
Command follows the new leader's position, even if the nominee is outside the party.
Use `SWPG` only with a nearby, unrelated group you control.
The original checks neither distance nor consent and can create a parent cycle ([#164](https://github.com/mdhender/cairnage/issues/164), [#102](https://github.com/mdhender/cairnage/issues/102)).
Before `DGRP`, transfer stores out of every subgroup.
Cairnage rejects deletion involving separated bodies left behind, people in deeper subgroups or a dungeon cache.

## Practice a skill

Use `train("c#21", "sk#2")` for one day of self-study.
After the skill, the optional arguments are teacher, days, pure training time and maximum daily fee.
Allow more than 20 minutes per session.
Other work can stretch two days of study over several calendar days.
The default counts time spent learning.
Pure mode counts experience toward the goal and also stops when the time budget runs out.
The character can abandon ineffective study after three days.
Check the completion report for experience: the original can award it and then report a time error on the next day ([#169](https://github.com/mdhender/cairnage/issues/169)).

Only individual characters can train or teach here.
Group and soldier pupils are unsupported.
After the subject, `teach` takes days, daily fee, class size and an optional list of accepted characters.
The defaults are one day, no fee and ten places.
`train("c#21", "sk#2", "c#24", 2)` requests that teacher.
Waiting for an absent teacher costs the pupil the day.
Even a matching teacher or guild cannot pass the original location check.
A failed lesson can leave the pupil unavailable for other orders.
Languages (`la#`) require a teacher and cannot be learned by self-study.

## Traveling as a party

Use `move("g#31", "33")` to travel two areas east or `move_to("g#31", "18/17")` to head for coordinates.
Give the order to the outer group, not to each member.
The group must stand directly in an area.
Characters, soldier units and direct subgroups travel with it.
A solo character must also stand directly in an area.

The member with the least time limits the travel day.
Everyone spends the time used, and nobody ends with more than that starting limit.
The slowest walker sets the pace before adjustments for party size, leadership, tactics and guides.
Each group shares the weight of its members' gear and passengers separately.
The original drops ordinary group stores from the load calculation ([#129](https://github.com/mdhender/cairnage/issues/129)).

A rider must carry the mount selected in their travel equipment.
If the horse is in group stores, use the `TRIT` and `EQUP` examples above before moving.
Start outdoors for travel rehearsals because `EXIH` cannot take a buyer out of town ([#95](https://github.com/mdhender/cairnage/issues/95)).
Speed also depends on terrain, weather, day or night, ableness, armor, load and scouting.

After the traveler and route, the optional arguments are minimum speed, preferred mode, enforce mode, night travel, prefer downstream, prefer left stream, use roads and pay tolls.
Leave a slot empty for its default.
By default the engine selects the fastest available mode and uses roads.
Modes are 1 walk, 2 fly, 3 sail and 4 swim.
For example, `move("g#31", "3", , 3, True)` requires sailing.
`move("g#31", "33", , , , , , , False, False)` disables the road bonus and toll permission.
The report can still mention the road ([#137](https://github.com/mdhender/cairnage/issues/137)).

Routes can follow river and coastal edges.
A slow crossing can stop the party at the near bank.
The recovered engine records fords and toll preferences but does not require a ford, collect tolls or use special connections ([#133](https://github.com/mdhender/cairnage/issues/133)).
Currents, day-only travel, separated souls, mutations, scouting or charting utensils and mounted soldiers in subgroups remain unsupported.

An unfinished journey continues automatically.
Check the group's location in **Your world** on later days because the original leaves continuation messages in the first day's report ([#118](https://github.com/mdhender/cairnage/issues/118)).

## Buildings and local services

Use a solo character for `ENTB` and `VTAV`.
The original can reject a group with direct character members as enslaved even when everyone is free ([#40](https://github.com/mdhender/cairnage/issues/40)).
Public services check the building's condition, room size, carried items and local attitudes.
A visit can provide rest, treatment or information.
The fee limits the affordable stay in half-day increments, but the original never collects it ([#159](https://github.com/mdhender/cairnage/issues/159)).

`visit_taverns("c#24")` requests one day in a settlement with at least 100 inhabitants and adequate food and luxury goods.
Visitors spend their own coins first.
The group covers shortfalls and soldiers, although the affordability check reads group 12's balance ([#153](https://github.com/mdhender/cairnage/issues/153)).
Omit the final significance argument to skip rumors.
A positive value reserves 40% of the visit for listening.
Visitors can meet residents, learn rumors, gamble or wake up with a hangover.
Reports omit pictures and condense descriptions.
Online sites, magical services, dungeon adventures, combat, robbery, quests and private story exchanges remain unavailable.

## Rehearsal and restart

`go test . -run '^TestCondition' -count=1` checks live values, skipped orders, label resolution, syntax errors and a retry after reopening the database.

`go test . -run '^TestOfflineTraining$' -count=1` runs four days, reopens the world and checks the teaching order, self-study experience, completion status and database integrity.

`go test . -run '^TestOfflineSubgroups$' -count=1` attaches one party and dissolves another.
It verifies that a second position cannot dissolve the first party, then checks the saved groups, private reports and database integrity after restart.

`go test . -run '^TestOfflineVisits$' -count=1` starts one character outdoors and another already in town.
The first enters and leaves public lodging and tries a direct visit.
The second pays for a tavern visit.
The test reopens the database and checks both locations, the orders, payment, private reports and integrity.
Neither character crosses a settlement boundary.

`go test . -run '^TestOfflineDiscovery$' -count=1` starts two positions in the same settlement.
One finds a hidden building and examines a ruby.
Only that player receives the results.
After restart the completed orders remain, but `FIND` saves no new location knowledge ([#105](https://github.com/mdhender/cairnage/issues/105)).
`CHAT` runs its own search without looking inside other places.
Searches and examinations do not support breakable magical tools.

`go test . -run '^TestOfflinePartyReports$' -count=1` starts two parties outdoors with equipment sets and gear.
Both players use their private reports to equip and travel, then submit fresh foraging orders after restart.
The test checks the resulting food stores, privacy and database integrity.

`go test . -run '^TestOfflineTwoPositions$' -count=1` runs both daily turns and two consecutive five-day turns.
The five-day scenario issues initial reports, reopens the completed world for fresh moves and replays the first day of turn two.
It checks private results, costs, queued orders, saved possessions, training and database integrity.

### Seed the two Perditia starts

Use a fresh directory and the pristine Game 10 copy.
Keep all output local.
Each run generates new synthetic passwords inside the private move templates.
Never substitute exchange credentials or reuse templates from a different seed.

```sh
go run ./cmd/seed -source games/perditia/start.db -positions cmd/seed/example.json -out .cairnage-start
```

The [example](cmd/seed/example.json) uses separate account, position and character IDs.
Use a unique alphanumeric login starting with a letter (12 characters maximum).
Set either `X` and `Y` on map 10 or `Town` alone.
List the main character first, followed by any direct followers.
`Items` maps item IDs to quantities, `Skills` maps skill IDs to XP and `TravelWeapon` names an owned weapon for the travel set's clinch slot.
Seeding rejects IDs still attached to orders, reports or cached owners, including position 1 on the clean snapshot ([#43](https://github.com/mdhender/cairnage/issues/43)).

Run the one-day command below.
Check for two day 226 reports in `.cairnage-initial/cycle-1/reports/`.
Pair each report with only its matching `.cairnage-start/position-N.txt` and brief:

- Position 21: [outdoors](cmd/seed/outdoors.txt).
  Check the knife, foraging skill and grassland at (21,10).
- Position 22: [town](cmd/seed/town.txt).
  Check the shillings, food and adventuring skill.
  The brief supplies local targets missing from the report.

For the example only, assemble the first inbox without editing the database:

```sh
umask 077
mkdir .cairnage-moves1 && (
  set -e
  for p in 21 22; do
    brief=outdoors
    if [ "$p" = 22 ]; then brief=town; fi
    template=.cairnage-start/position-$p.txt
    { head -1 "$template"; cat "cmd/seed/$brief.txt"; tail -1 "$template"; } > ".cairnage-moves1/position-$p.txt"
  done
)
```

Continue with the first five-day command.
Check day 231 for both legs of the trip, foraging, paid work, timber and the training result.
Training can award XP despite an error ([#169](https://github.com/mdhender/cairnage/issues/169)).
The alternative school and hiring orders can trigger the known search warning ([#105](https://github.com/mdhender/cairnage/issues/105)).

### Run two five-day turns

Start with a private Game 10 copy prepared for two active positions, synthetic logins and an initial report due tomorrow.
Use a fresh output directory each time.
The simulator never delivers reports.
After each run, read each position's own `cycle-*/reports/position-*.txt` and write a new inbox before continuing.

```sh
go run ./cmd/simulate -game 10 -source .cairnage-start/world.db -days 1 -out .cairnage-initial
go run ./cmd/simulate -game 10 -source .cairnage-initial/world.db -days 5 -inbox .cairnage-moves1 -out .cairnage-turn1
go run ./cmd/simulate -game 10 -source .cairnage-turn1/world.db -days 5 -inbox .cairnage-moves2 -out .cairnage-turn2
```

For example, if the town report shows character 21, skill 2 and the previous attempt at building 7, use these lines inside the next move:

```text
seek: find(c#21,b#7,0)
if ORSU("seek") then rest(1,c#21)
train(2,c#21,sk#2)
```

For the outdoor party, use the new group ID under **Your world**, for example `if HAST("g#31") > 0 then rest(1,g#31)`.
The number before the executor is a day offset.
Labels only refer to orders in the current move.

### Check private delivery on a fresh seed

**Withhold both reports.** A wrong-position refusal reveals an unseen character's name and profession from an ID alone ([#175](https://github.com/mdhender/cairnage/issues/175)).
Only the sender gets the refusal, but the text itself discloses the identity.

Run `python3 tools/rehearse.py` from the repository root with Python 3.9+ and the clean `games/perditia/start.db`.
It runs the seed and simulation commands in a private temporary directory, inspects the actual English and German files and removes the directory on exit.
It sends nothing.
A nonzero exit blocks delivery.
The current failure is the position 22 character name in position 21's day 236 report.

| Report day | What to check |
| ---------: | ------------- |
|        226 | Both historical move headers are masked. After a simulated controller change, the new controller sees the follower's inventory and only the old controller gets the previously addressed event. |
|        231 | The outdoor and town compiler summaries charge 2 and 3 lines respectively. Each includes only that player's orders. |
|        236 | The wrong-owner order and the refused building visit each cost 1 line and exhaust 3 attempts. The false `HAST > 2` costs 2 lines and retains all 3 retries. The three direct-visit warnings on days 232–234 are [#95](https://github.com/mdhender/cairnage/issues/95). |
|        241 | Both positions receive a report. The scout returns to (20,10). The town's missing move adds no compiler feedback or submission. The false order still has 3 retries. The town can submit `odd_jobs(c#100002)` next. |

### Recover a failed day without repeating moves

Quarantine the entire failed run, including any reports already written.
Never restart from its partial `world.db`.
For a failure on day 232, the first day after the day 231 report, verify that `cycle-1/before.db` and `cycle-1/moves/` contain the pending day and the complete original submissions.
If either is missing or incomplete, return to the last completed world and its preserved inputs instead.
Replay exactly one day in a new directory:

```sh
go run ./cmd/simulate -game 10 -days 1 -source .cairnage-turn2/cycle-1/before.db -inbox .cairnage-turn2/cycle-1/moves -out .cairnage-replay
```

Check that day 232 is complete and idle.
No report is due yet.
The rehearsal forces report generation to fail, then compares the replay with an independent successful day: characters, holdings, skills, market stock, positions, costs, queue, retries, events and recipients.
Only compare that day for equality.
Later cycles reseed from the clock.

For these two already compiled moves, resume the remaining four days **without an inbox**:

```sh
go run ./cmd/simulate -game 10 -days 4 -source .cairnage-replay/world.db -out .cairnage-resumed
```

Inspect `.cairnage-resumed/cycle-4/reports/` together with `.cairnage-resumed/world.db`.
Require day 236 complete, one report per expected position, no duplicate charges, `PRAGMA integrity_check` returning `ok` and no `PRAGMA foreign_key_check` rows.
Review all warnings and both files for disclosures before considering delivery.
Use the resumed world for the next turn only after review.

### Beta decision: two prepared starts only

Both Game 10 positions received reports on days 226, 231 and 236.
Neither needed a database edit between turns.
Day 232 replayed with matching characters, possessions, order results, costs, retries and report recipients.
Both completed worlds and the replay returned `ok` from `PRAGMA integrity_check` and no rows from `PRAGMA foreign_key_check`.

| Scope               | Rehearsal result |
| ------------------- | ---------------- |
| Unaided after setup | The outdoor player formed a party, equipped a knife, traveled east and foraged. The arrival report gave the new group ID and coordinates. The town player earned money, bought timber, found the school again and gained experience despite the training error. Both conditional rests ran. |
| Prepared starts     | Start one player outdoors with gear and one in a populated settlement. Supply provisions, funds and relevant skills. Brief the town player on market stock, public buildings and a living independent recruit. The initial report lacked those targets. The school refused admission and the recruit declined after negotiations. An earlier attempt targeted a dead character and a tavern with a food shortage. |
| Blocked             | Players cannot enter or leave settlements or use direct building visits ([#95](https://github.com/mdhender/cairnage/issues/95)). Standalone charting fails ([#151](https://github.com/mdhender/cairnage/issues/151)). A successful search does not persist new knowledge ([#105](https://github.com/mdhender/cairnage/issues/105)). |

The wrong-owner test deliberately borrowed the town character ID from the other report.
Only the sender saw the refusal.
It cost one line, as did the refused direct visit.
The false `HAST > 2` order stayed queued with all three retries and cost two lines including the test.

Before offering a journey between town and wilderness, decide separately whether to correct the settlement location check and test a round trip.
To remove the starting brief, report visible local targets and market stock with usable IDs.
Movement already supplied the arrival information for this route.

## Unavailable catalog entries

| Family                                                                       | Codes |
| ---------------------------------------------------------------------------- | ----- |
| [Travel and access](https://github.com/mdhender/cairnage/issues/78)          | EXDU EXID |
| [Groups and units](https://github.com/mdhender/cairnage/issues/79)           | ADTY CALL COSO RDTY SEFG SPSO TRSO |
| [Encounters](https://github.com/mdhender/cairnage/issues/82)                 | ARR ASS ATK BFR BRB CAPT CONV CWAR ESC FREE KIDN PLND RSC SEDC SPY STEL STRP TACT THRT |
| [Magic, pending spell guards](https://github.com/mdhender/cairnage/issues/4) | CAIS CASP |
| Knowledge and quests                                                         | CLRW QUQU RVKN |
| Settings, communication and other commands                                   | LIST REAO REOR SEND SETA SETC SETG SETP SPAC SU |

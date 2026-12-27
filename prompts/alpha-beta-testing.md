# Alpha + Beta Testing

Set up the cairnage beta test environment on this machine.
Treat the first beta as a rough alpha: I'll run turns by hand from the command line, players write orders as text move files, and I'll babysit each cycle.
Keep everything scriptable and repeatable.
Don't build a service or a UI.

## World

Start from a copy of the imported Game 10 world in `cairnage.db`, and use the Perditia map.
First confirm that Perditia is in the map tables and list every table that refers to it or to the historical positions.
Show me that list before you delete anything.
Then remove the historical positions and their characters, groups, units, report history, deeds and location knowledge.
Hand any owned estates, residences or followers to the game master or delete them, following the ownership rules from #15.
When you finish, the economy, markets, settlements, roads and rivers should still run a day without warnings.

## Starting characters

Write a `cmd/seed` command that reads a plain data file listing each tester's position, account, characters, starting location and gear, and creates them directly in the database.
Put the logic in Go functions with clear inputs, such as `CreatePosition` and `CreateCharacter`, so other tools can call them later.
Don't port the original setup download (#68).
Seed a synthetic first position so you avoid the empty-store failure in #71.
Starting gear must include equipped travel equipment so that MOV and MOVT work.

TBD: Number of testers and starting location.

## File exchange

Players upload move files to pbem.pbbgaming.com and download reports from it, in place of email.
Find out how the exchange works (API, upload and download paths, authentication, file naming) and summarize it for me before you write code against it.
Then write scripts that pull new move files into a fresh inbox for each cycle and publish each position's reports to that player only.
Keep credentials out of Git and out of move files.
Don't change the engine's move-file format.
The exchange carries the files unchanged.

TBD: Exchange docs, URL or account details.

## Turn runbook

Write a short `BETA.md` covering one cycle from start to finish: pull moves, run `cmd/simulate` into a new output directory, check the results, publish reports, and replay a failed day from `before.db` and its `moves/`.
Also list the preserved original bugs testers will hit, at least #95 (no entering or leaving settlements), #118 (journey messages after the first day are lost) and #133 (no fords or tolls), written so I can send it to players.

## Definition of Done

- a dry run of at least three cycles with two or three seeded test positions, using hand-written orders that go through the exchange both ways.

## Open Issues and Bugs

Implement the engine as written, bugs and all.

When something breaks during setup, log it as an issue instead of fixing original behavior.

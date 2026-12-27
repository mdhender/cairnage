**Phase 3 is underway.** The first implementation batch is complete, tested and pushed to `main` as [0.5.0-alpha](https://github.com/mdhender/cairnage/commit/23bf3b996d59d61c553b5ca0a3be4d3e407fcc4e).

## Implementation plan

I traced the February 2008 simulation cycle and created 14 implementation issues, assigned to you, under [Phase 3 tracker #24](https://github.com/mdhender/cairnage/issues/24).

| Batch   | Scope | Issues | Status |
| ------- | ----- | ------ | ------ |
| 3.01    | Day preparation, checkpoint and random seed | [#8](https://github.com/mdhender/cairnage/issues/8) | ✅ Complete |
| 3.02    | Simulation entry, status and error handling | [#9](https://github.com/mdhender/cairnage/issues/9) | Next |
| 3.03–04 | Move intake, validation and compilation | [#10](https://github.com/mdhender/cairnage/issues/10), [#11](https://github.com/mdhender/cairnage/issues/11) | Open |
| 3.05–06 | Beginning-of-day processing | [#12](https://github.com/mdhender/cairnage/issues/12), [#13](https://github.com/mdhender/cairnage/issues/13) | Open |
| 3.07    | Order scheduling and REST execution | [#14](https://github.com/mdhender/cairnage/issues/14) | Open |
| 3.08–11 | Ownership, supply, economy and end-of-day processing | [#15](https://github.com/mdhender/cairnage/issues/15)–[#18](https://github.com/mdhender/cairnage/issues/18) | Open |
| 3.12    | Player reports and counters | [#19](https://github.com/mdhender/cairnage/issues/19) | Open |
| 3.13    | First complete offline simulation cycle | [#20](https://github.com/mdhender/cairnage/issues/20) | Open |
| 3.14    | Playable order set and beta rehearsal | [#21](https://github.com/mdhender/cairnage/issues/21) | Open |

The shortest practical route to beta is a complete cycle supporting one real order, **REST**, followed by movement, groups, supplies, trade and encounters.
The snapshot contains 97 order definitions, but implementing every order before exercising a complete cycle would delay integration unnecessarily.

## First batch verified

The engine now prepares a pending module day, creates a private SQLite checkpoint, initializes a repeatable random stream and calculates the scenario month.

On a disposable Game 10 copy:

| Property         | Before | After  |
| ---------------- | -----: | -----: |
| Module day       |    225 |    226 |
| Day completed    | Yes    | No     |
| Random seed      | 289343 | 289343 |
| Calculated month |        |      8 |
| Positions        |     11 |     11 |
| Active positions |     10 |     10 |

Both the working copy and checkpoint passed SQLite integrity and foreign-key checks.
The original `cairnage.db` remains untouched.

All three required local checks passed:

- `go test ./...`
- `CGO_ENABLED=0 go test ./...`
- `CGO_ENABLED=0 go vet ./...`

## Assumptions and discrepancies

I reviewed the six existing open database issues and linked their implications to the relevant implementation batches.
I also filed two additional findings:

- [#22](https://github.com/mdhender/cairnage/issues/22):
  Unspecified worker execution ordering.
  Use deterministic local execution while preserving explicit ordering and shuffling.
- [#23](https://github.com/mdhender/cairnage/issues/23):
  The original movement update copies child movement to its parent, contrary to its comment.
  Preserve the implemented behavior pending a separate fix.

The random stream uses Go's PCG generator rather than reproducing historical VBA sequences, consistent with the kickoff requirements.

**No current blocker.** The engine cannot yet execute a complete turn.
I recommend proceeding with [#9: simulation entry and error handling](https://github.com/mdhender/cairnage/issues/9), followed by move intake and compilation.

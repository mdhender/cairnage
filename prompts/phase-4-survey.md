**I recommend porting group travel next, followed by equipment, exploration, and training.** We should continue expanding the engine rather than working through the legacy bug backlog.

Cairnage `0.15.0-alpha` now supports 15 of the 97 catalog entries as playable actions, plus six control entries and comments.
We've made considerable progress since the first offline rehearsal, but several features still don't work together.

## Where we are

I checked the recovered Game 10 database against the current engine.

| Active player-controlled objects   | Count |
| ---------------------------------- | ----: |
| Characters                         |    35 |
| Characters in groups               |    29 |
| Characters directly on the map     |     5 |
| Characters directly in settlements |     1 |
| Groups                             |    13 |

**83% of player-controlled characters are in groups, and we cannot move groups.**
Players can create groups, join them, leave them, forage together and trade together, but they cannot travel together.

That makes group movement the clearest immediate opportunity to improve playability.

## Recommended next batch

I'd organize the next phase around making an adventuring party playable over multiple turns.

| Priority | Work | Orders or capabilities |
| -------: | ---- | ---------------------- |
|        1 | Group movement | Group `MOV` and `MOVT`, soldiers, leadership, speed, encumbrance, multi-day travel |
|        2 | Extended travel | Mounts, roads, rivers, crossings, alternate travel modes |
|        3 | Equipment and possessions | `EQUP`, `DITM`, `CRIT`, expanded `TRIT` |
|        4 | Player reports | Inventory, equipment, skills, group composition, soldier units and available resources |
|        5 | Exploration and discovery | `FIND`, `CHRT`, `EXAI`, `EXAB`, `EXAH` |
|        6 | Buildings and local activities | `ENTB`, `EXIB`, `VBUI`, `VTAV` |
|        7 | Recruitment and organization | `HIRE`, `DISM`, `APLD`, `DGRP`, `SWPG` |
|        8 | Character development | `TRN`, `TEAC`, `TRWO` |
|        9 | Conditional orders | `HASI`, `HAST`, `HASA`, location predicates and logical operators |
|       10 | Beta rehearsal | Multiple positions playing consecutive five-day turns |

These are implementation batches, not necessarily individual commits.

The recovered source has substantial implementations for these systems.
We also have useful foundations in the existing movement, character, inventory, location and group ports.

I'd give **player reports** particular attention.
The current report implementation provides a useful summary, but players need considerably more information to make informed decisions without inspecting the database.

## What I would defer

| System                          | Reason |
| ------------------------------- | ------ |
| Combat                          | The original attack path never initiates combat ([#107](https://github.com/mdhender/cairnage/issues/107)). |
| Magic                           | Large dependency surface and unresolved spell behavior. |
| Dungeon adventures              | Better tackled once ordinary movement, equipment and exploration work. |
| Criminal and diplomatic actions | Benefit from completing discovery, recruitment and character interaction first. |
| Quests and stories              | Depend on knowledge, discovery and more complete character interactions. |
| GPU                             | Still unnecessary for an offline engine beta. |

I would continue recording source defects and undefined behavior as we encounter them, preserving the original behavior under our existing porting rules.

The settlement entry and exit defect ([#95](https://github.com/mdhender/cairnage/issues/95)) is one I would flag as a **future beta blocker**, but I wouldn't interrupt the port to fix it yet.

## The next beta milestone

I'd consider the next phase successful when two independent players can:

- Read their reports and understand their characters, possessions and surroundings.
- Organize and equip adventuring parties.
- Travel together across multiple days.
- Find food, earn money and trade.
- Explore their surroundings and discover other characters.
- Recruit followers and improve skills.
- Submit conditional orders based on previous results.
- Continue playing subsequent turns without database intervention.

That would give us a meaningful **noncombat adventure beta**, even with the remaining legacy defects.

**My recommendation is to plan this as Phase 4: Adventuring Parties and Exploration.** Start with the unfinished group movement portion of [#78](https://github.com/mdhender/cairnage/issues/78), then work through the batches above.
Keep the existing defect backlog separate from the porting plan.



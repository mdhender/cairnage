# Dungeon Crawls

**You don't play dungeons room by room or combat round by round.**

Because it is a play-by-email game, you outfit your party, assign everyone's combat tactics, set your expedition goals, and send `explore_dungeon`.
The engine then simulates the entire delve and every skirmish automatically, returning a narrative story of what happened in your next turn report.

## 1. Preparing and entering a dungeon

Always send a **group of characters** into a dungeon, not a lone hero or an army.
Soldiers do nothing inside dungeons (only characters fight, search, and carry loot), and a lone character cannot create an entrance cache, which can prevent them from resuming or exiting a multi-day delve.

Before you enter, you set up your party's **equipment** (`equip`), individual **tactics** (`set_tactic`), and the `explore_dungeon` order's options: how many days to spend, primary and secondary **goals** (such as `$TAKE_ALL_TREASURE`, killing all hostiles, scouting, or fetching an item or story), and whether the party should parley, steal, or assassinate.

When the party reaches the dungeon on the scheduled day, three things happen at the door:

1. **Finding the entrance.**
   The party searches for the dungeon and tries its open entries from easiest to most hidden.
2. **Stashing the cache.**
   Group supplies, oversized items, most animals, and anyone who cannot breathe or fit inside (or is too badly hurt) are left at the entrance in a cache group to be picked up on the way out.
   If too many characters have to stay behind, the whole group cancels the delve.
3. **The loyalty check.**
   Every follower sizes up the dungeon's danger and checks their loyalty, bravery, prudence, and morality (killing goals count as evil; freeing captives counts as good).
   Your leader can try to talk reluctant followers into going; refusers stay outside, and if the leader backs out, nobody goes in.

## 2. Exploring room by room

Each dungeon level is generated from a fixed random seed, so its rooms, corridors, and staircases stay the same if you return later (minus whatever you already looted or triggered).
Most wilderness lairs are a single great hall, while full dungeons span multiple levels connected by staircases.

Your party moves one room at a time:

- **Navigation.**
  If a neighboring room holds something unexplored, they step into it.
  Otherwise they spend 45 seconds checking their map (**charting** or **adventuring** check) to find the shortest safe route around traps and foes they chose to avoid.
  If they fail the check, they lose their bearings and wander into a random adjoining room.
- **Doors.**
  Locked doors are tried with any matching key, then lock picking, then brute strength (the party stacks its strongest members to bash it down).
- **Traps.**
  Traps sit in corridors or under doors and items.
  The party tries to **discover**, **identify**, and **disarm** them.
  If they spot a trap they cannot disarm, they walk around it—or a ruthless member may drive an animal or slave over it first.
  Unsprung traps strike random party members (with the leader slightly safer) for physical damage or special effects like poison, then count as spent.
- **Treasure and stories.**
  Characters search rooms with spying, traps, or adventuring, appraise loot with trading and arcane lore, and load up based on carry weight and greed.
  Any dungeon lore inscriptions are read on the spot.
- **Meetings.**
  When the party meets monsters or another group in a room, both sides roll spotting checks for surprise.
  Depending on fear, dislike, parley settings, and your dungeon goals, the encounter can turn into a greeting, a duel between blood enemies, a stealthy theft or assassination, a flight, or an outright fight.
- **Recovery.**
  Every third empty room, tired members pause five minutes to rest.
  After any trap or fight, the party's best healer (with at least level 1 in *healing/medicine*) gives first aid to everyone, and morale and compassion checks decide whether the party carries badly wounded or fallen comrades back toward the exit.

When your goals are complete, the party heads for an exit, collects its entrance cache, and earns adventuring experience.
If the party runs out of time for the day, its place and plan are saved right where it stands so your next `explore_dungeon` (or `exit_dungeon`) picks up from there.

## 3. How character combat runs

Small clashes (roughly fewer than 20 to 30 fighters on one side; bigger forces switch to the army battle system) play out blow by blow in **3-second rounds**.

#### Before the first blow

Every character keeps two outfits: **travel equipment** and **combat equipment** ("battle dress").
With enough warning before a fight, fighters put on their combat gear and draw the weapon matching the distance—ranged weapons beyond 75 m, melee weapons at middle distance, or clinch weapons inside 1 m.
Each side forms rows across the available space: frontline melee fighters in front, archers behind them, and non-combatants at the back.
(In open-world fights, if both sides brought heralds, the heralds may negotiate a settlement before steel is drawn.)

### Tactics and desperation

Your main lever over how a character fights is `set_tactic`.
Useful options include:

- `$CAREFULLY_ENGAGE` (balanced melee; the default)
- `$CHARGE_INTO_MELEE` (aggressive melee, much higher chance to swing each round)
- `$ONLY_RANGED_ATTACKS` (stay back and shoot or throw)
- `$CONCENTRATE_ON_DUTY` (bodyguard an assigned character or object)
- `$TREAT_WOUNDED` (administer first aid to allies at half health or less)
- `$COWER` or `$FLEE` (avoid fighting and escape once no enemy is close)

Inside a group, you also set a **desperation tactic** (default `$FLEE`) that kicks in automatically when a character drops below 90% health, or below 50% if you enable late desperation.

### Blow by blow

Each 3-second round resolves in order of **initiative**, driven by quickness, ableness (health, freshness, armor hindrance, and load), and combat skill.
A fighter's **combat ability** blends half `personal combat` and half their weapon skill (and drops sharply if they are tired, wounded, fighting in the dark, stunned, knocked down, or swinging a weapon too heavy for them).

Swinging leaves you vulnerable: your defense drops to zero mid-swing and recovers afterward, so a fast opponent can catch you open.
Each strike makes up to three opposed rolls of attack versus defense:

- **3 successes:** a solid hit to a randomly chosen body zone.
- **1–2 successes:** a glancing blow that drains the target's freshness (stamina) without drawing blood.
- **1–2 failures:** a clean miss (against a rider, the mount may take the blow instead).
- **3 failures:** a fumble, which can damage or break a weapon, make a clumsy fighter drop it, or leave their guard wide open.

Armor on the struck body zone absorbs damage against that attack type (wearing down on hard hits).
Any damage that gets through reduces health based on the victim's life and constitution.
Lucky or severe blows trigger **critical hits**: bleeding, poison, stun, knockdowns, disarms, or permanent ailments like crippled limbs.

### Morale and the aftermath

A fighter drops out of combat when killed (`≤ 0%` health), badly wounded (`≤ 5%` health), exhausted (`< 10%` freshness), or after fleeing clear of enemies.
Whenever a side loses its leader, suffers its first death, or drops past strength thresholds (75%, 50%, 33%, 20%), its **morale** degrades and every remaining fighter tests bravery or breaks and runs.

Once one side has no one left willing and able to fight, the winners scoop up weapons and missiles from the field (or take captives if ordered to capture), everyone gains experience in the exact combat skills they used—**doubled inside a dungeon**—and each side receives a ~30-sentence prose account of the fight.

## A few game quirks worth knowing

- **Pack a real healer, not dungeon auto-magic.**
  The dungeon code had placeholder hooks for automatic spellcasting (healing wounds, disarming traps, unlocking doors), but they were never connected to the actual spell engine.
  A skilled healer with `healing/medicine` is what actually saves lives underground.
- **Watch your safety flags.**
  In the original code, `explore_dungeon`'s "maximum danger" cap and "leave when time runs out" toggle were ignored—a party that ran out of time stayed inside until you sent `exit_dungeon` or another `explore_dungeon` order.
- **Some checks ran backwards in the 2004 VBA.**
  Lock picking on dungeon doors had an inverted success test, and fleeing a dungeon encounter miscalculated party speed—quirks that made bringing strong, well-armored companions far safer than relying on stealthy retreats alone.

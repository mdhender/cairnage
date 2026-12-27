# New Player

**A slow-burn fantasy play-by-email (PBeM) game that blends tabletop RPG depth with a living medieval world simulation with no fixed win condition.**

You decide what you want to be: a lone dungeon-delving dwarf, a guild of thieves, an arcane researcher, a merchant house, or a lord commanding followers and soldiers.

## The historical game...

### The world and your starting position

Most play took place in **Paths to Power**, a module set on the continent of the **Midlands** on the world of Arthia.
The map is a massive 350 by 250 grid of 20 km squares containing over a thousand towns and cities, roughly 17,500 countryside estates, tens of thousands of NPCs, and distinct peoples modeled after medieval European cultures (with their own languages, faiths, and tech levels).
Smaller trial games also existed, such as the **Perditia** archipelago and **Eternal War**, a short 4-to-8-player battle scenario.

Before you play, you use a web setup tool to spend a budget of **setup points** (typically around 100) to design your **position**.
Every position centers on one **main character**, who is effectively "you" in the world.
Depending on how you spend your points, you can start with one seasoned hero, a small party of companions, or a noble with followers, buildings, land titles, and troops.

### How a turn actually plays

The game does not run on real-time clicks or synchronized weekly deadlines.
Instead, **the world ticks forward continuously**, usually one to three game days per real-world workday (roughly 5 to 15 game days per week, on a 361-day calendar of twelve 30-day moons plus Darkday).
The world keeps moving whether you send orders or not.

Your part is a simple loop:

1. **Read your reports.**
   The gamemaster emails you PDF or text reports covering what happened since your last turn: character sheets, event logs, rumors you overheard, market prices, and map sightings.
2. **Write a move file.**
   You write a plain-text schedule of dated orders for your characters and groups, or build it with the downloadable **GPU** (Graphical Player Utility), which draws your explored map and checks syntax.
3. **Email it in and wait.**
   You send your move file to CJ Games (with a minimum gap of game days between moves, such as 5 days in test games or up to 15 in full games).
   As the world reaches each order's date, the engine runs it and sends your next batch of reports.

A beginner's move looks like simple scripted instructions, one per line:

```text
begin_mys(10, 42, "George", 1001, "secret")
examine_habitation("c#123")
visit_taverns("c#123", , , , 10)
odd_jobs("c#123", 1, $NO)
end_mys()
```

Each character gets one day of time per game day, roughly enough for one substantial task.
Because the world can change between the day you write an order and the day it runs, you can attach **retries**, **repeats**, and `if ... then ...` conditions so your characters adapt instead of wasting days.

### Characters, followers, and loyalty

Characters are built with tabletop RPG detail.
They have attributes on a 0 to 6 human scale (3 is average), classes that decide which skills they learn fastest, personality traits (such as brave or greedy), morality, faith, health, freshness (stamina), wounds, and ailments.
Everyone also needs about **one ration of food per day**, or they starve within a month.

The twist is that **only your main character obeys you unconditionally**.
Every other character in your position is a follower who answers either to your main character or to one intermediate lieutenant.
Whenever you give a follower a dangerous, illegal, costly, or immoral order, the game checks their loyalty, traits, and conscience.
Push a good character to assassinate someone, or fail to pay their wages, and they may refuse or walk out.
Other players can also try to bribe, befriend, seduce, or threaten your followers away from you.

### What you actually do in the game

Because the game has no single goal, play branches into several overlapping systems:

- **Exploring, rumors, and dungeons.**
  Characters visit taverns to pick up rumors about nearby lairs, monsters, and treasure, or chat with locals to uncover quests and world lore.
  Multi-level **dungeons** are resolved automatically room by room inside a single turn based on your party's tactics and goals, so you send a fellowship in and read the blow-by-blow adventure in your next report.
- **Experimenting with universal magic.**
  Magic is split into three schools: **Intuitionism** (bards, seers, sorcerers), **Scholasticism** (alchemists, conjurers, illusionists, astrologers, magesmiths), and **Divination** (divine faith magic used by druids, necromancers, white mages, and witches).
  Instead of a fixed spell list, you combine **spell symbols** into formulas with no illegal combinations, leaving millions of possible spells to discover.
  Every spell obeys one law of balance: **effect equals effort**, weighed across your skill, casting time, ingredients, focus items, and spiritual **aura**.
- **Trading, hiring, and crime.**
  Towns and estates run an automatic background economy, farming, crafting, eating, paying taxes, and shifting prices with the seasons.
  You can check market prices, buy and sell goods, hire NPCs (easier in towns packed with the right profession), or work odd jobs to pay your keep.
  If you prefer the shadows, you can spy, steal, kidnap, or assassinate, though getting spotted puts a regional warrant on your head and risks arrest at town gates.
- **Leading groups and armies.**
  Characters and soldiers travel together in **groups** (called fellowships, bands, or armies depending on size, with larger armies able to hold smaller tactical subgroups).
  Combat and battles are computer-simulated using behavioral tactics you choose ahead of time.

### What made this feel unusual

Two design choices gave the original game its distinct flavor.

- First, **you play by feel rather than spreadsheets**:
  exact formulas were kept secret, stats in reports are rounded, and reports reflect what your characters saw and believed rather than omniscient truth.
- Second, **the scope was famously ambitious**:
  while the character, tavern, dungeon, crime, and magic systems saw active play, parts of the original grand design (such as sieges, full court trials, and player-created alliances) were never finished during the 2003–2008 run, so most players experienced it as an unusually deep party-based RPG set inside a vast, ticking medieval world.

# First Turn

Your first turn starts before you write a single order: **you receive "Turn 0" in your inbox**, read what your characters know and carry, email back your first plain-text move file, and wait roughly a week for **Turn 1** to tell you how it went.

## Step 1: Open your Turn 0 reports

After you finish spending your setup points on the website and submit your position, CJ Games emails you a bundle of initial reports (usually HTML or PDF files, or a data package if you use the Graphical Player Utility).
Nothing has happened yet; Turn 0 confirms your starting setup and gives you your bearings.

Suppose you created a small starting pair in a town called Oldbridge: your main character, **Sir Edric** (a noble), and one loyal follower, **Mira** (a thief).
You open three reports first:

1. **Position Summary.**
   This is your quick reference sheet.
   You jot down your character IDs and exact starting locations:

   ```text
   123   Sir Edric of Millbrook   Oldbridge (#321)
   124   Mira 'the Wren'          Oldbridge (#321)
   ```

   Location matters immediately:
   if a character starts inside a castle or building rather than out in the town, you must order them to step outside before they can walk around town or leave for the road.
2. **Character Reports.**
   You skip memorizing every stat and check four things on each sheet: their **class level** (for example, `noble 2.00`), their **skills** (who knows `trading` or `personal combat` at level 1 or higher?), their **health** (`100%`), and their **possessions**.
   Every character starts with clothes, class-appropriate gear, a bit of food (remember they eat about 1 food per day), and a purse of **shillings (#1)**.
3. **Event Report (Setup Locality Knowledge).**
   This reads like a short letter or diary entry describing what your characters already know about the neighborhood: nearby towns with their map coordinates, local flavor descriptions, rumors of dangerous caves or ruins, any local quests, and a small grid map of surrounding 20 km squares.

## Step 2: Plan and write Move 1

You don't rush straight into a dungeon on day one.
You have no map of the town's buildings, you don't know what food or weapons cost at market, and you probably haven't heard the latest local rumors.

In the original game, a typical first move covers about five game days and focuses on **reconnaissance, rumors, and covering your daily keep**.
You open a plain-text editor (or the GPU utility) and write one order per line between `begin_mys` and `end_mys`:

```text
begin_mys(10, 42, "Sir Edric", 1001, "mysecret")

examine_habitation("c#123")
visit_taverns("c#123", , , , 10)
market_prices(, , 1, "c#124")
odd_jobs("c#123", 1, $NO)

end_mys()
```

Here is what each line actually tells your characters to do:

- `examine_habitation("c#123")` sends Sir Edric walking through Oldbridge to scout its layout and buildings (so next turn you will have building IDs for places like the city hall, temples, or guildhalls).
- `visit_taverns("c#123", , , , 10)` sends him to buy drinks and listen for rumors about nearby lairs, monsters, and treasures, capping his tab at 10 shillings.
  The blank commas leave earlier optional fields (specific tavern, days, urgency) at their defaults.
- `market_prices(, , 1, "c#124")` sends Mira to check local market prices.
  The three leading slots before `"c#124"` are **date**, **retries**, and **repeats**; setting repeats to `1` tells her to check prices once, then check again the next day so you can see whether prices are moving before you shop next turn.
- `odd_jobs("c#123", 1, $NO)` tells Sir Edric to spend a day earning a few shillings at honest work.
  Passing `$NO` keeps him out of illegal jobs (which pay better, especially for a thief, but risk a warrant and a night in prison).

Because you didn't put explicit dates on these lines, they start on the earliest day your move is taken in.
Each character has one day of time per game day, roughly enough for one substantial task; if Sir Edric runs out of hours on day one, the game automatically carries his remaining orders over to the next day without burning their retries.

### Step 3: Email the move and check the compiler reply

You attach that text file to an email and send it to CJ Games (`turn@...`).
When the server receives it, the **order compiler** checks your syntax right away and sends back a compilation report.

A key quirk for new players: **compiling only checks grammar, not reality.**
It confirms that `visit_taverns` is a real order and your quotes and commas match.
Any line with a typo is dropped.
Whether Sir Edric actually has 10 shillings or is still standing in Oldbridge isn't checked until the simulation reaches that game day.

### Step 4: Wait a week and read Turn 1

Over the next several days, the gamemaster advances the shared world a few game days at a time.
Once your move cycle has passed, your **Turn 1** reports land in your inbox:

- **Scheduled Orders** shows every line you sent, along with its status (such as `"executed with positive result"` or an error if something stopped it) and an **Order number**.
- **Events** matches each Order number to a short narrative entry: the list of buildings Sir Edric spotted in Oldbridge, a tavern rumor about a goblin-infested cave two squares east, Mira's market price sheet for food and daggers, and the few shillings Sir Edric earned at odd jobs.
- **Updated Character Sheets** show your remaining food, fresh shillings, any tiny skill gains from doing the work, and your current health and freshness.

## Where Turn 2 goes from here

With Turn 1 in hand, the real game opens up.
On your second move you have real numbers and leads, so you typically send Mira to `buy` food and gear at the market prices she scouted, have Sir Edric `create_group` so both characters can travel and share food as one fellowship, ask for a local `query_quest` at a building he found, and add `if ... then ...` fallback orders (such as `if has_time_left(...) then visit_taverns(...)`) so nobody sits idle if an earlier order finishes early or fails.
By Turn 3, your fellowship steps out of town (`exit_habitation`) and heads into the wilderness after that cave rumor.

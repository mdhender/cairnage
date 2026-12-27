# Spell Casting

**There has no fixed spell list.**

Instead of memorizing "Fireball" or "Cure Light Wounds" from a rulebook, you assemble spells out of **spell symbols** like syllables forming a word, and every spell obeys one rule called the **law of balance**: the effect of a spell equals the effort put into it.

## Spell symbols and formulas

Every magic skill comes with its own vocabulary of **spell symbols**.
Each symbol works on its own (many carry a complete basic effect, like finding food or healing minor wounds), or you can chain symbols from the same skill together into a **formula** separated by `+` signs:

```text
cast_spell("c#125", "prana vata+agni kapha", , list("c#123", "c#124"))
```

A few rules make spellcraft feel like real experimentation:

- **There are no illegal combinations.**
  Any string of symbols from one magic skill does *something* when cast on a valid target, even if the effect is too weak to notice.
  (You cannot mix symbols from two different skills in the same formula.)
- **You discover recipes as a player.**
  A character never needs to "learn a formula," only its individual symbols.
  If you hear about a strong combination or invent one yourself, your caster can try it right away as long as they know each symbol.
- **Doubling a symbol saves ingredients.**
  Writing `++` repeats the symbol before it without consuming its ingredient a second time (so `"prana vata++agni kapha"` casts as `"prana vata+prana vata+agni kapha"`).
- **Order matters differently by school.**
  Each symbol defines pieces of the spell (effect type, range, duration, casting time), and your school decides how those pieces combine.

## The three schools of magic

Magic groups its skills into three schools with very different flavors and mechanics:

| School            | Classes & Skills | How symbols combine |
| ----------------- | ---------------- | ------------------- |
| **Intuitionism**  | Bard (*musicmaking*), Seer (*clairvoyance*), Sorcerer (*sorcery*) | Symbols blend by average or majority, weighted uniquely for each individual caster. |
| **Scholasticism** | Alchemist (*alchemy*), Astrologer (*astrology*), Conjurer (*conjuring*), Illusionist (*illusionism*), Magesmith & Scholastic Mage (*runecraft*), Mystic (*chronomancy*) | Rigid slots: each position in the formula sets a specific part of the spell, so symbol order strictly controls the result. |
| **Divination**    | Druid (*animism*), White Mage (*white magic*), Necromancer (*necromancy*), Witch (*witchcraft*) | Designed around a dominant symbol (in the original engine, the first symbol in the formula sets the slots). |

Three quirks catch new players off guard:

1. **Divination means divine faith magic, not fortune-telling.**
   Seeing the future is *clairvoyance* (Intuitionism).
   Divine magic depends on faith and morality: white magic rewards good characters, while necromancy and witchcraft reward evil ones.
2. **Intuitive casters need an inborn gift.**
   Anyone can learn *musicmaking*, but only a character born with the **golden tune** can cast magic with it (just as *clairvoyance* requires **second sight** and *sorcery* requires a **hypnotic voice**).
   Taking the skill during character setup grants the gift automatically.
3. **Tricksters are not real mages.**
   *Legerdemain* looks like magic to onlookers, but in the lore it is pure sleight of hand.

## The law of balance: how casting effort works

When you cast a spell, the engine weighs what you are asking for (strength, range, duration, number of targets) against the effort you put in.
If your effort falls short, the spell either weakens or only works by chance.
If you fail badly, the miscast hurts your health and freshness.

You control the effort side through optional parameters in `cast_spell`:

- **Aura (0 to 200%).**
  Aura is your caster's spiritual energy, which slowly regenerates with the phases of the moon.
  By default a spell can spend up to 100% of your max aura, and you can flip a `$YES` flag to overreach down to `-100%` aura when desperate.
- **Casting time ("maturity").**
  A spell cast faster than its effect lasts is "immature" and weaker; spending extra time strengthens it.
  Lasting magic is expensive: as a rule of thumb, a permanent effect takes roughly ten times the aura of a one-day spell (about a month's aura versus three days' worth).
- **Ingredients and focus items.**
  Some symbols require an ingredient (the spell fails without it) or accept optional ones to boost power.
  A specifically named item counts three times as much as a generic item of the right magical essence (such as light, earth, or metal), while an item of an *opposed* essence actually drains the spell.
- **Effect factor.**
  Leave it blank to pour your full effort into the strongest result possible, or set a multiplier (such as `1.8` for an 80% boost) to make the spell all-or-nothing and save leftover aura if you overpower it.
- **Local aura and resistance.**
  Casting in a magic forest boosts your spell (1.5×), while a haunted forest or gloomy wasteland weakens it (0.67×).
  Every target resists every spell at full strength, even friendly buffs.

Be careful where you cast: **some towns outlaw magic**, and casting in public there can bring the guards down on you.
Magic items work more simply: anyone with the item's required activation skill can trigger it with `cast_item_spell("c#125", "i#555", list("c#123"))`.

## One honest caveat about this implementation

Several planned pieces of the magic rules were never finished in the engine.
No order ever let characters learn, research, forget, or transcribe new symbols in play, casting straight from spellbooks was never wired up, and multi-caster rituals and divine miracles stayed unimplemented.
In practice, **the symbols you bought during character setup (1 to 3 setup points each) were your permanent toolkit**, and the real magic game was experimenting with combinations, timing, ingredients, and aura to uncover formulas nobody else had found.

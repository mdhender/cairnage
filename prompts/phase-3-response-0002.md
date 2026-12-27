**Phase 3 is complete.**

All 14 implementation issues, including [#21](https://github.com/mdhender/cairnage/issues/21), and the [Phase 3 tracker](https://github.com/mdhender/cairnage/issues/24) are closed.

Version `0.14.0-alpha` is pushed to `main` in [commit `f165b0a`](https://github.com/mdhender/cairnage/commit/f165b0a).

### Playable orders

| Order | Supported behavior |
|---|---|
| `REST` | Character, group and soldier recovery |
| `MOV` | Single-step, unladen solo travel with terrain costs and sightings |
| `ODDJ` | Legal employment, preparation time and monetary rewards |

ORDERS.md documents all 97 catalog entries, supported syntax and remaining limitations.

### Beta rehearsal

Two positions successfully played consecutive turns on a prepared Game 10 copy.
Movement, earnings, recovery, private reports and checkpoint replay all passed verification through day 235.
All local test suites and vet passed.

**The engine is ready for limited offline playtesting.** Broader beta testing still needs equipped characters and multi-day travel.
The original Game 10 snapshot remains unchanged.

### Recommended next batch

| Issue | Scope |
|---|---|
| [#78](https://github.com/mdhender/cairnage/issues/78) | Extended movement and settlement access |
| [#79](https://github.com/mdhender/cairnage/issues/79) | Groups and leadership |
| [#80](https://github.com/mdhender/cairnage/issues/80) | Foraging and inventory transfers |
| [#81](https://github.com/mdhender/cairnage/issues/81) | Market purchases and sales |
| [#82](https://github.com/mdhender/cairnage/issues/82) | Encounters and combat |

I recommend starting with **#78**, since every outdoor solo character in the recovered Game 10 snapshot currently carries equipment and has assigned duties.

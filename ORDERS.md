# Cairnage order reference

Cairnage 0.37.0-alpha runs 54 of the 97 orders in the February 2008 catalog, and 18 of those 54 never succeed because of bugs in the original.
Another 22 orders compile but do nothing in this round: combat, dungeons, crimes, magic, warrants and soldier units.
It also accepts all 9 conditional expressions and 10 of the 12 compiler controls (the other two are `;` comments, which are stripped, and `list`, which is rejected).

Beta players can only use what's listed here, so this reference shows, for every catalog entry, its code, English and German syntax, whether it runs, and the open issues that affect it.
The summary tables give the quick answer; the details after them give the full syntax.

| Status | Count | Meaning |
| ------ | ----- | ------- |
| Ported | 23 | Runs as the original does, bugs included |
| Ported, partly fails | 13 | Some forms or options fail the way they did in the original |
| Ported, always fails | 18 | Compiles and queues, but a legacy bug stops every attempt |
| No-op | 22 | Compiles and costs its lines, but reports that it isn't available this round |
| Supported / stripped / not supported | 19 / 1 / 1 | Compiler controls and expressions |

## Writing an order

Each move file starts with `begin_Mys(game, position, login, account, password)` and ends with `end_Mys()`.
Give the order by its English or German name (for example `rest` or `ruhe`) or by either code (`REST` or `RUHE`), in any letter case.
The catalog's 11 synonyms, such as `visit_tavern` and `enter_dungeon`, are accepted too.

Before the executor, an action can take an optional date offset and retry count, and some also take a repeat count; the details say which.
The first quoted argument that isn't a date marks the start of the order's own arguments.
An unsupported order or option costs the game's syntax penalty (0.1 lines in Game 10) and never enters the queue.
An accepted order can still fail when the engine checks the actor or location.

The syntax lines come straight from the catalog.
`[...]` marks optional arguments and `?` marks a yes/no flag.
The executor type is the catalog's; a ported order may accept fewer kinds of executor, as noted in [ORDERS.md](https://github.com/mdhender/cairnage/blob/main/ORDERS.md), which also has worked examples.

## Summary by order

### Compiler control

| Code (EN / DE) | English | German | Status | Open issues |
| -------------- | ------- | ------ | ------ | ----------- |
| AND / UND | and | und | Supported | – |
| BMYS | begin\_Mys | beginne\_Mys | Supported | – |
| COMM / KOMM | ; | ; | Stripped | – |
| EMYS | end\_Mys | beende\_Mys | Supported | – |
| IF / WENN | if | wenn | Supported | – |
| LIST | list | Liste | Not supported | – |
| NOT / NCHT | not | nicht | Supported | – |
| OR / ODER | or | oder | Supported | – |
| SD | set\_date | setze\_Datum | Supported | [#27](https://github.com/mdhender/cairnage/issues/27) |
| SU / SDR | set\_urgency | setze\_Dringlichkeit | Supported | – |
| THEN / DANN | then | dann | Supported | – |
| XOR / ENOD | xor | entweder\_oder | Supported | – |

### Expressions

| Code (EN / DE) | English | German | Status | Open issues |
| -------------- | ------- | ------ | ------ | ----------- |
| HASA / HATT | has\_ableness | hat\_Tauglichkeit | Supported | [#172](https://github.com/mdhender/cairnage/issues/172) |
| HASI / HATG | has\_item | hat\_Gegenstand | Supported | – |
| HAST / HATZ | has\_time\_left | hat\_Zeit\_übrig | Supported | – |
| INBU / INGE | inside\_building | in\_Gebäude | Supported | – |
| INGR | inside\_group | in\_Gruppe | Supported | – |
| INHA / INSI | inside\_habitation | in\_Siedlung | Supported | – |
| INSA / IMGG | in\_same\_area | im\_gleichen\_Gebiet | Supported | – |
| ISFO / ISGM | is\_my\_follower | ist\_mein\_Gefolgsmann | Supported | – |
| ORSU / BEER | order\_successful | Befehl\_erfolgreich | Supported | [#173](https://github.com/mdhender/cairnage/issues/173) |

### Character actions

| Code (EN / DE) | English | German | Status | Open issues |
| -------------- | ------- | ------ | ------ | ----------- |
| ARR / VHAF | arrest | verhafte | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| ASS / ATT | assassinate | Attentat | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| ATK / ANGR | attack | greife\_an | No-op | [#82](https://github.com/mdhender/cairnage/issues/82), [#107](https://github.com/mdhender/cairnage/issues/107), [#181](https://github.com/mdhender/cairnage/issues/181) |
| BFR / FRND | befriend | freunde\_an | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203) |
| BRB / BST | bribe | besteche | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203) |
| BUY / KAUF | buy | kaufe | Ported | [#85](https://github.com/mdhender/cairnage/issues/85), [#86](https://github.com/mdhender/cairnage/issues/86), [#87](https://github.com/mdhender/cairnage/issues/87), [#128](https://github.com/mdhender/cairnage/issues/128) |
| CAIS / ZAGS | cast\_item\_spell | Zaubergegenstand | No-op | [#207](https://github.com/mdhender/cairnage/issues/207) |
| CAPT / FANG | capture | nehme\_gefangen | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| CASP / ZASP | cast\_spell | Zauberspruch | No-op | [#207](https://github.com/mdhender/cairnage/issues/207) |
| CHAT / REDE | chat | rede\_mit | Ported | [#101](https://github.com/mdhender/cairnage/issues/101), [#106](https://github.com/mdhender/cairnage/issues/106), [#109](https://github.com/mdhender/cairnage/issues/109), [#125](https://github.com/mdhender/cairnage/issues/125), [#165](https://github.com/mdhender/cairnage/issues/165), [#206](https://github.com/mdhender/cairnage/issues/206) |
| CHRT / KART | chart | kartografiere | Ported, always fails | [#151](https://github.com/mdhender/cairnage/issues/151) |
| CLRW / FORB | claim\_reward | fordere\_Belohnung | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203), [#204](https://github.com/mdhender/cairnage/issues/204) |
| CONV / ÜBZG | convince | überzeuge | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203) |
| CRIT / FEGG | craft\_item | fertige\_Gegenstand | Ported, always fails | [#93](https://github.com/mdhender/cairnage/issues/93), [#138](https://github.com/mdhender/cairnage/issues/138), [#139](https://github.com/mdhender/cairnage/issues/139), [#143](https://github.com/mdhender/cairnage/issues/143) |
| CWAR / ESTB | create\_warrant | erstelle\_Steckbrief | No-op | [#176](https://github.com/mdhender/cairnage/issues/176) |
| DISM / ENTL | dismiss | entlasse | Ported | [#64](https://github.com/mdhender/cairnage/issues/64), [#206](https://github.com/mdhender/cairnage/issues/206) |
| DITM / ZGEG | destroy\_item | zerstöre\_Gegenstand | Ported | [#146](https://github.com/mdhender/cairnage/issues/146) |
| ENTB / BEGE | enter\_building | betrete\_Gebäude | Ported | [#40](https://github.com/mdhender/cairnage/issues/40), [#72](https://github.com/mdhender/cairnage/issues/72), [#156](https://github.com/mdhender/cairnage/issues/156), [#157](https://github.com/mdhender/cairnage/issues/157), [#158](https://github.com/mdhender/cairnage/issues/158), [#159](https://github.com/mdhender/cairnage/issues/159) |
| ENTH / BEST | enter\_habitation | betrete\_Stadt | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#96](https://github.com/mdhender/cairnage/issues/96) |
| EQUP / AUSR | equip | ausrüste | Ported, partly fails | [#140](https://github.com/mdhender/cairnage/issues/140), [#141](https://github.com/mdhender/cairnage/issues/141), [#145](https://github.com/mdhender/cairnage/issues/145) |
| ESC / ENTK | escape | entkomme | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| EXAB / UTGB | examine\_building | untersuche\_Gebäude | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#148](https://github.com/mdhender/cairnage/issues/148) |
| EXAH / UTST | examine\_habitation | untersuche\_Stadt | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95) |
| EXAI / UTGE | examine\_item | untersuche\_Gegenstand | Ported | [#149](https://github.com/mdhender/cairnage/issues/149), [#150](https://github.com/mdhender/cairnage/issues/150) |
| EXDU / ERVE | explore\_dungeon | erforsche\_Verlies | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| EXIB / VEGE | exit\_building | verlasse\_Gebäude | Ported, partly fails | [#155](https://github.com/mdhender/cairnage/issues/155), [#158](https://github.com/mdhender/cairnage/issues/158) |
| EXID / VEVE | exit\_dungeon | verlasse\_Verlies | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| EXIH / VEST | exit\_habitation | verlasse\_Stadt | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#96](https://github.com/mdhender/cairnage/issues/96) |
| FIND | find | finde | Ported | [#105](https://github.com/mdhender/cairnage/issues/105), [#152](https://github.com/mdhender/cairnage/issues/152) |
| FOR / NAHR | forage | sammle\_Nahrung | Ported | [#124](https://github.com/mdhender/cairnage/issues/124), [#126](https://github.com/mdhender/cairnage/issues/126), [#142](https://github.com/mdhender/cairnage/issues/142) |
| FREE / FREI | free | lasse\_frei | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| HIRE / HEUE | hire | heuer\_an | Ported | [#58](https://github.com/mdhender/cairnage/issues/58), [#64](https://github.com/mdhender/cairnage/issues/64), [#127](https://github.com/mdhender/cairnage/issues/127), [#163](https://github.com/mdhender/cairnage/issues/163), [#167](https://github.com/mdhender/cairnage/issues/167), [#206](https://github.com/mdhender/cairnage/issues/206) |
| KIDN / ENTF | kidnap | entführe | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| MARK | market\_prices | Marktpreise | Ported | [#104](https://github.com/mdhender/cairnage/issues/104), [#128](https://github.com/mdhender/cairnage/issues/128) |
| MOV / BEW | move | bewege | Ported | [#83](https://github.com/mdhender/cairnage/issues/83), [#113](https://github.com/mdhender/cairnage/issues/113), [#114](https://github.com/mdhender/cairnage/issues/114), [#115](https://github.com/mdhender/cairnage/issues/115), [#116](https://github.com/mdhender/cairnage/issues/116), [#117](https://github.com/mdhender/cairnage/issues/117), [#118](https://github.com/mdhender/cairnage/issues/118), [#119](https://github.com/mdhender/cairnage/issues/119), [#129](https://github.com/mdhender/cairnage/issues/129), [#130](https://github.com/mdhender/cairnage/issues/130), [#131](https://github.com/mdhender/cairnage/issues/131), [#132](https://github.com/mdhender/cairnage/issues/132), [#133](https://github.com/mdhender/cairnage/issues/133), [#134](https://github.com/mdhender/cairnage/issues/134), [#135](https://github.com/mdhender/cairnage/issues/135), [#136](https://github.com/mdhender/cairnage/issues/136), [#137](https://github.com/mdhender/cairnage/issues/137) |
| MOVT / BEWZ | move\_to | bewege\_zu | Ported | [#83](https://github.com/mdhender/cairnage/issues/83), [#114](https://github.com/mdhender/cairnage/issues/114), [#115](https://github.com/mdhender/cairnage/issues/115), [#116](https://github.com/mdhender/cairnage/issues/116), [#117](https://github.com/mdhender/cairnage/issues/117), [#118](https://github.com/mdhender/cairnage/issues/118), [#129](https://github.com/mdhender/cairnage/issues/129), [#130](https://github.com/mdhender/cairnage/issues/130), [#131](https://github.com/mdhender/cairnage/issues/131), [#133](https://github.com/mdhender/cairnage/issues/133), [#134](https://github.com/mdhender/cairnage/issues/134), [#135](https://github.com/mdhender/cairnage/issues/135), [#136](https://github.com/mdhender/cairnage/issues/136), [#137](https://github.com/mdhender/cairnage/issues/137) |
| ODDJ / ARBT | odd\_jobs | Gelegenheitsarbeiten | Ported, partly fails | [#84](https://github.com/mdhender/cairnage/issues/84) |
| PLND | plunder | plündern | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| QUQU / AUFT | query\_quest | erfrage\_Auftrag | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203) |
| REST / RUHE | rest | ruhe | Ported | [#30](https://github.com/mdhender/cairnage/issues/30), [#38](https://github.com/mdhender/cairnage/issues/38), [#39](https://github.com/mdhender/cairnage/issues/39), [#40](https://github.com/mdhender/cairnage/issues/40), [#42](https://github.com/mdhender/cairnage/issues/42) |
| RSC / RETT | rescue | rette | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| RVKN / ERWI | reveal\_knowledge | erzähle\_Wissen | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203), [#205](https://github.com/mdhender/cairnage/issues/205) |
| SEDC / VRFÜ | seduce | verführe | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203) |
| SELL / VERK | sell | verkaufe | Ported | [#88](https://github.com/mdhender/cairnage/issues/88), [#89](https://github.com/mdhender/cairnage/issues/89), [#90](https://github.com/mdhender/cairnage/issues/90), [#91](https://github.com/mdhender/cairnage/issues/91), [#92](https://github.com/mdhender/cairnage/issues/92), [#111](https://github.com/mdhender/cairnage/issues/111), [#112](https://github.com/mdhender/cairnage/issues/112), [#128](https://github.com/mdhender/cairnage/issues/128) |
| SEND | send\_message | sende\_Nachricht | Ported | [#200](https://github.com/mdhender/cairnage/issues/200), [#201](https://github.com/mdhender/cairnage/issues/201), [#202](https://github.com/mdhender/cairnage/issues/202) |
| SPAC / SPAK | special\_action | spezielle\_Aktion | Ported | [#188](https://github.com/mdhender/cairnage/issues/188), [#189](https://github.com/mdhender/cairnage/issues/189) |
| SPSO / TESO | split\_soldier\_unit | teile\_Soldateneinheit | No-op | [#177](https://github.com/mdhender/cairnage/issues/177) |
| SPY / SPIO | spy | spioniere | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| STEL | steal | stehle | No-op | [#181](https://github.com/mdhender/cairnage/issues/181), [#182](https://github.com/mdhender/cairnage/issues/182) |
| STRP / PLGF | strip\_prisoner | plündere\_Gefangene | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| TEAC / LEHR | teach | lehre | Ported, partly fails | [#169](https://github.com/mdhender/cairnage/issues/169), [#170](https://github.com/mdhender/cairnage/issues/170), [#171](https://github.com/mdhender/cairnage/issues/171) |
| THRT / DROH | threaten | bedrohe | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203) |
| TRN | train | trainiere | Ported, partly fails | [#169](https://github.com/mdhender/cairnage/issues/169), [#170](https://github.com/mdhender/cairnage/issues/170), [#171](https://github.com/mdhender/cairnage/issues/171) |
| TRWO / BEWU | treat\_wounds | behandle\_Wunden | Ported, always fails | [#168](https://github.com/mdhender/cairnage/issues/168) |
| VBUI / BGEB | visit\_building | besuche\_Gebäude | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#159](https://github.com/mdhender/cairnage/issues/159) |
| VTAV / BTAV | visit\_taverns | besuche\_Tavernen | Ported, partly fails | [#153](https://github.com/mdhender/cairnage/issues/153), [#160](https://github.com/mdhender/cairnage/issues/160), [#161](https://github.com/mdhender/cairnage/issues/161) |

### Organizational actions

| Code (EN / DE) | English | German | Status | Open issues |
| -------------- | ------- | ------ | ------ | ----------- |
| ADTY / APFL | assign\_duty | auferlege\_Pflicht | Ported, always fails | [#95](https://github.com/mdhender/cairnage/issues/95), [#196](https://github.com/mdhender/cairnage/issues/196) |
| APLD / BEAN | appoint\_leader | bestimme\_Anführer | Ported | [#162](https://github.com/mdhender/cairnage/issues/162) |
| CALL / MOBI | call\_to\_arms | Mobilmachung | No-op | [#180](https://github.com/mdhender/cairnage/issues/180) |
| CGRP / EGRP | create\_group | erschaffe\_Gruppe | Ported, partly fails | [#98](https://github.com/mdhender/cairnage/issues/98), [#99](https://github.com/mdhender/cairnage/issues/99), [#103](https://github.com/mdhender/cairnage/issues/103) |
| COSO / VESO | combine\_soldier\_units | vereinige\_Soldateneinheiten | No-op | [#179](https://github.com/mdhender/cairnage/issues/179) |
| DGRP / LGRP | dissolve\_group | löse\_Gruppe\_auf | Ported | [#166](https://github.com/mdhender/cairnage/issues/166) |
| JOGR / TGRU | join\_group | trete\_Gruppe\_bei | Ported, partly fails | [#100](https://github.com/mdhender/cairnage/issues/100), [#103](https://github.com/mdhender/cairnage/issues/103) |
| LEGR / VGRU | leave\_group | verlasse\_Gruppe | Ported | [#97](https://github.com/mdhender/cairnage/issues/97), [#103](https://github.com/mdhender/cairnage/issues/103) |
| RDTY / EPFL | relieve\_duty | entlasse\_von\_Pflicht | Ported, partly fails | [#197](https://github.com/mdhender/cairnage/issues/197), [#198](https://github.com/mdhender/cairnage/issues/198), [#199](https://github.com/mdhender/cairnage/issues/199) |
| REAO / WIAB | revoke\_all\_orders | widerrufe\_alle\_Befehle | Ported | [#185](https://github.com/mdhender/cairnage/issues/185) |
| REOR / WIBE | revoke\_orders | widerrufe\_Befehl | Ported | [#183](https://github.com/mdhender/cairnage/issues/183), [#184](https://github.com/mdhender/cairnage/issues/184) |
| SEFG / EGRU | separate\_from\_group | entferne\_von\_Gruppe | Ported, partly fails | [#186](https://github.com/mdhender/cairnage/issues/186), [#187](https://github.com/mdhender/cairnage/issues/187) |
| SETA | set\_account\_parameter | setze\_Kontoparameter | Ported, always fails | [#195](https://github.com/mdhender/cairnage/issues/195) |
| SETC | set\_character\_parameter | setze\_Charakterparameter | Ported, partly fails | [#190](https://github.com/mdhender/cairnage/issues/190), [#191](https://github.com/mdhender/cairnage/issues/191), [#192](https://github.com/mdhender/cairnage/issues/192), [#193](https://github.com/mdhender/cairnage/issues/193) |
| SETG | set\_group\_parameter | setze\_Gruppenparameter | Ported, partly fails | [#190](https://github.com/mdhender/cairnage/issues/190), [#191](https://github.com/mdhender/cairnage/issues/191), [#192](https://github.com/mdhender/cairnage/issues/192) |
| SETP | set\_position\_parameter | setze\_Positionsparameter | Ported, partly fails | [#190](https://github.com/mdhender/cairnage/issues/190), [#191](https://github.com/mdhender/cairnage/issues/191), [#192](https://github.com/mdhender/cairnage/issues/192), [#194](https://github.com/mdhender/cairnage/issues/194) |
| SWPG / WEOB | switch\_parent\_group | wechsle\_Obergruppe | Ported | [#102](https://github.com/mdhender/cairnage/issues/102), [#164](https://github.com/mdhender/cairnage/issues/164) |
| TACT / TAKT | set\_tactic | bestimme\_Taktik | No-op | [#181](https://github.com/mdhender/cairnage/issues/181) |
| TRIT / ÜBGE | transfer\_item | übergebe\_Gegenstand | Ported | [#120](https://github.com/mdhender/cairnage/issues/120), [#121](https://github.com/mdhender/cairnage/issues/121), [#122](https://github.com/mdhender/cairnage/issues/122), [#126](https://github.com/mdhender/cairnage/issues/126), [#147](https://github.com/mdhender/cairnage/issues/147) |
| TRSO / ÜBSO | transfer\_soldier\_unit | übergebe\_Soldateneinheit | No-op | [#178](https://github.com/mdhender/cairnage/issues/178) |

## Syntax and details

### Compiler control

### AND / UND: and / und

**Supported.**

```text
and()
und()
```

Costs 0 lines.

### BMYS: begin\_Mys / beginne\_Mys

**Supported.**
First line of every move file.

```text
begin_Mys(<game>,<position>,<name>,<account>,<password>[,<compile date>])
beginne_Mys(<Spiel>,<Position>,<Name>,<Konto>,<Kodewort>[<Kompilierdatum>])
```

Costs 0 lines.

### COMM / KOMM: ; / ;

**Stripped.**
Everything after `;` is removed, even inside quotes.

```text
; [<comment>]
; [<Kommentar>]
```

Costs 0 lines.

### EMYS: end\_Mys / beende\_Mys

**Supported.**
Last line of every move file.

```text
end_Mys()
beende_Mys()
```

Costs 0 lines.

### IF / WENN: if / wenn

**Supported.**
Checked when the order comes up; a false condition keeps the order queued without spending a retry.

```text
if()
wenn()
```

Costs 0 lines.

### LIST: list / Liste

**Not supported.**
The original only renames `list` to VBA's `Array`, so a list means something only as an argument to `cast_spell` and `cast_item_spell`.
Those orders don't run this round ([#207](https://github.com/mdhender/cairnage/issues/207)), so an order line with `list` is rejected.

```text
list()
Liste()
```

Costs 1 line.

### NOT / NCHT: not / nicht

**Supported.**

```text
not()
nicht()
```

Costs 0 lines.

### OR / ODER: or / oder

**Supported.**

```text
or()
oder()
```

Costs 0 lines.

### SD: set\_date / setze\_Datum

**Supported.**
Changes the default day for later orders.

```text
set_date([<new date>])
setze_Datum([<neues Datum>])
```

Costs 0.1 lines.

Open issues: [#27](https://github.com/mdhender/cairnage/issues/27).

### SU / SDR: set\_urgency / setze\_Dringlichkeit

**Supported.**
Marks later orders as urgent (a nonzero number or `true`) or not urgent (`0` or `false`).

```text
set_urgency(<new urgency>)
setze_Dringlichkeit(<neue Dringlichkeit>)
```

Costs 1 line.

### THEN / DANN: then / dann

**Supported.**

```text
then()
dann()
```

Costs 0 lines.

### XOR / ENOD: xor / entweder\_oder

**Supported.**

```text
xor()
entweder_oder()
```

Costs 0 lines.

### Expressions

### HASA / HATT: has\_ableness / hat\_Tauglichkeit

**Supported.**
Two fully able group members return 0.75.

```text
has_ableness(<char./group/soldier unit>)
hat_Tauglichkeit(<Char./Gruppe/Soldateneinheit>)
```

Costs 1 line.

Open issues: [#172](https://github.com/mdhender/cairnage/issues/172).

### HASI / HATG: has\_item / hat\_Gegenstand

**Supported.**
Group stores exclude members' personal items.

```text
has_item(<char./group/building>,<item>)
hat_Gegenstand(<Char./Gruppe/Gebäude>,<Gegenstand>)
```

Costs 1 line.

### HAST / HATZ: has\_time\_left / hat\_Zeit\_übrig

**Supported.**
A group returns its member with the least time left.

```text
has_time_left(<char./group/soldier unit>)
hat_Zeit_übrig(<Char./Gruppe/Soldateneinheit>)
```

Costs 1 line.

### INBU / INGE: inside\_building / in\_Gebäude

**Supported.**

```text
inside_building(<own character/group>,<building>[,<ignore groups?>])
in_Gebäude(<eigener Charakter/Gruppe>,<Gebäude>[,<ignoriere Gruppen?>])
```

Costs 1 line.

### INGR: inside\_group / in\_Gruppe

**Supported.**
Direct membership only.

```text
inside_group(<own character/group/soldier unit>,<group>)
in_Gruppe(<eigener Charakter/Gruppe/Soldateneinheit>,<Gruppe>)
```

Costs 1 line.

### INHA / INSI: inside\_habitation / in\_Siedlung

**Supported.**

```text
inside_habitation(<own character/group>,<habitation>[,<ignore groups?>,<ignore buildings?>])
in_Siedlung(<eigener Charakter/Gruppe>,<Stadt>[,<ignoriere Gruppen?>,<ignoriere Gebäude?>])
```

Costs 1 line.

### INSA / IMGG: in\_same\_area / im\_gleichen\_Gebiet

**Supported.**

```text
in_same_area(<area or own building/character/group/habitation1>,<area or own building/character/group/habitation2>)
im_gleichen_Gebiet(<Gebiet oder eigenes Gebäude/Charakt./Gruppe/Stadt1>,<Gebiet oder eigenes Gebäude/Charakt./Gruppe/Stadt2>)
```

Costs 1 line.

### ISFO / ISGM: is\_my\_follower / ist\_mein\_Gefolgsmann

**Supported.**

```text
is_my_follower(<character>)
ist_mein_Gefolgsmann(<Charakter>)
```

Costs 1 line.

### ORSU / BEER: order\_successful / Befehl\_erfolgreich

**Supported.**
Success or half-success of a labeled order; add `$NO` to require full success.

```text
order_successful(<compiler tag>[,<include half successful?>])
Befehl_erfolgreich(<Kompiliermarke>[,<auch halberfolgreiche?>])
```

Costs 0 lines.

Open issues: [#173](https://github.com/mdhender/cairnage/issues/173).

### Character actions

### ARR / VHAF: arrest / verhafte

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
arrest(<char./group>,<target character>[,<preparation days>,<urgent?>,<bribe amount>])
verhafte(<Char./Gruppe>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<Bestechungssumme>])
```

Optional leading date offset, retries.
Costs 1 line.

### ASS / ATT: assassinate / Attentat

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
assassinate(<character>,<target character>[,<preparation days>,<urgent?>,<enter target building?>,<bribe amount>])
Attentat(<Charakter>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<betrete Zielgebäude?>,<Bestechungssumme>])
```

Optional leading date offset, retries.
Costs 1 line.

### ATK / ANGR: attack / greife\_an

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
attack(<char./group>,<target char./group/building/estate/habitation>[,<urgent?>,<maximum number of enemies>,<take prisoners?>])
greife_an(<Char./Gruppe>,<Zielchar./-gruppe/-gebäude/-landgut/-stadt>[,<dringlich?>,<maximale Anzahl Gegner>,<mache Gefangene?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#82](https://github.com/mdhender/cairnage/issues/82), [#107](https://github.com/mdhender/cairnage/issues/107).

### BFR / FRND: befriend / freunde\_an

**Ported, always fails.**
After the preparation days, every order stops at the search for the target, so nothing happens and no further time is used.
The checks before the search still apply and report their own failures.

```text
befriend(<character>,<target character>[,<preparation days>,<urgent?>,<bribe amount>])
freunde_an(<Charakter>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<Bestechungssumme>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203).

### BRB / BST: bribe / besteche

**Ported, always fails.**
After the preparation days, every order stops at the search for the target, so nothing happens and no further time is used.
The checks before the search still apply and report their own failures.

```text
bribe(<character>,<target character>[,<preparation days>,<urgent?>,<bribe amount>])
besteche(<Charakter>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<Bestechungssumme>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203).

### BUY / KAUF: buy / kaufe

**Ported.**
Running out of stock reads as running out of money.

```text
buy(<char./group>,<amount1>,<item1>[,<max price1>,<amount2>,<item2>,<max price2>,...])
kaufe(<Char./Gruppe>,<Menge1>,<Gegenstand1>[,<Maximalbetrag1>,<Menge2>,<Gegenstand2>,<Maximalbetrag2>,...])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#85](https://github.com/mdhender/cairnage/issues/85), [#86](https://github.com/mdhender/cairnage/issues/86), [#87](https://github.com/mdhender/cairnage/issues/87), [#128](https://github.com/mdhender/cairnage/issues/128).

### CAIS / ZAGS: cast\_item\_spell / Zaubergegenstand

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#207](https://github.com/mdhender/cairnage/issues/207)).
The compiler checks the character and the item name; it doesn't check the targets or the urgency.

```text
cast_item_spell(<character>,<item>[,<target(s)>,<urgent?>])
Zaubergegenstand(<Charakter>,<Gegenstand>[,<Ziel(e)>,<dringender Befehl>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

### CAPT / FANG: capture / nehme\_gefangen

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
capture(<char./group>,<target character>[,<preparation days>,<urgent?>,<enter target?>,<bribe amount>])
nehme_gefangen(<Char./Gruppe>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<betrete Zielgebäude?>,<Bestechungssumme>])
```

Optional leading date offset, retries.
Costs 1 line.

### CASP / ZASP: cast\_spell / Zauberspruch

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#207](https://github.com/mdhender/cairnage/issues/207)).
The compiler checks the character, requires a spell formula (which may be empty) and rejects negative casting time; it doesn't check the later arguments.

```text
cast_spell(<character>,<spell formula>[,<casting time>,<target(s)>,<focus item to use>,<ingredients>,<aura to use>,<go below 0% aura?>,<urgent?>,<effect factor desired>])
Zauberspruch(<Charakter>,<Zauberformel>[,<Zauberzeit>,<Ziel(e)>,<Gegenstand als Fokus>,<Zutaten>,<benutze Aura>,<gehe unter 0% Aura>,<dringlich?>,<gewünschter Effektfaktor>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

### CHAT / REDE: chat / rede\_mit

**Ported.**
Talk with a character nearby; keywords, rumors and stories are not supported.

```text
chat(<character>[,<target character>,<days doing this>,<urgent?>,<print ids?>,<keyword1>,<keyword2>,...])
rede_mit(<Charakter>[,<Zielcharakter>,<Ausführungstage>,<dringlich?>,<zeige Id-Nummern?>,<Stichwort1>,<Stichwort2>,...])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#101](https://github.com/mdhender/cairnage/issues/101), [#106](https://github.com/mdhender/cairnage/issues/106), [#109](https://github.com/mdhender/cairnage/issues/109), [#125](https://github.com/mdhender/cairnage/issues/125), [#165](https://github.com/mdhender/cairnage/issues/165), [#206](https://github.com/mdhender/cairnage/issues/206).

### CHRT / KART: chart / kartografiere

**Ported, always fails.**
The original passes an empty location and rejects every order.

```text
chart(<char./group>[,<days doing this>,<game object type1>,...])
kartografiere(<Char./Gruppe>[,<Ausführungstage>,<Spielweltobjekttyp1>,...])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#151](https://github.com/mdhender/cairnage/issues/151).

### CLRW / FORB: claim\_reward / fordere\_Belohnung

**Ported, always fails.**
Without all four arguments the order aborts with an error before it starts.
With them, it stops at the search for the target, so no reward is ever paid.

```text
claim_reward(<char./group>,<target character or building>[,<deed>,<character to deliver>,<give items even if incomplete?>])
fordere_Belohnung(<Char./Gruppe>,<Zielcharakter oder -gebäude>[,<Tat>,<abzuliefernder Charakter>,<überlasse Gegenstände auch bei Mißerfolg?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203), [#204](https://github.com/mdhender/cairnage/issues/204).

### CONV / ÜBZG: convince / überzeuge

**Ported, always fails.**
After the preparation days, every order stops at the search for the target, so nothing happens and no further time is used.
The checks before the search still apply and report their own failures.

```text
convince(<character>,<target character>[,<preparation days>,<urgent?>,<bribe amount>])
überzeuge(<Charakter>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<Bestechungssumme>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203).

### CRIT / FEGG: craft\_item / fertige\_Gegenstand

**Ported, always fails.**
Ordinary recipes fail because the original first looks up variation zero.

```text
craft_item(<char./group>,<amount>,<item>[,<days doing this>,<variation>])
fertige_Gegenstand(<Char./Gruppe>,<Summe>,<Gegenstand>[,<Ausführungstage>,<Variante>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#93](https://github.com/mdhender/cairnage/issues/93), [#138](https://github.com/mdhender/cairnage/issues/138), [#139](https://github.com/mdhender/cairnage/issues/139), [#143](https://github.com/mdhender/cairnage/issues/143).

### CWAR / ESTB: create\_warrant / erstelle\_Steckbrief

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#176](https://github.com/mdhender/cairnage/issues/176)).
The 2008 source has no player routine for it, so the compiler checks the catalog syntax.

```text
create_warrant(<character>,<target>,<region>,<number of minor offenses>,<number of major offenses>,<offence description>,<bounty>[,<player's order?>,<bounty variation>])
erstelle_Steckbrief(<Charakter>,<Ziel>,<Region>,<Anzahl der geringeren Vergehen>,<Anzahl der größeren Vergehen>,<Beschreibung der Vergehen>,<Kopfgeld>[,<Spielerbefehl?>,<Variation des Kopfgeldes>])
```

Optional leading date offset, retries.
Costs 1 line.

### DISM / ENTL: dismiss / entlasse

**Ported.**
Releases a direct follower at the same place.

```text
dismiss(<character>,<target character>[,<preparation days>,<urgent?>])
entlasse(<Charakter>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#64](https://github.com/mdhender/cairnage/issues/64), [#206](https://github.com/mdhender/cairnage/issues/206).

### DITM / ZGEG: destroy\_item / zerstöre\_Gegenstand

**Ported.**
No time is deducted; partial destruction can replace the whole stack.

```text
destroy_item(<char./group>,<amount1>,<item1>[,<amount2>,<item2>,...])
zerstöre_Gegenstand(<Char./Gruppe>,<Menge1>,<Gegenstand1>[,<Menge2>,<Gegenstand2>,...])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#146](https://github.com/mdhender/cairnage/issues/146).

### ENTB / BEGE: enter\_building / betrete\_Gebäude

**Ported.**
Enters owned, allied or public lodging; other public buildings offer a visit without moving inside.

```text
enter_building(<char./group>,<target building>[,<urgent?>])
betrete_Gebäude(<Char./Gruppe>,<Zielgebäude>[,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#40](https://github.com/mdhender/cairnage/issues/40), [#72](https://github.com/mdhender/cairnage/issues/72), [#156](https://github.com/mdhender/cairnage/issues/156), [#157](https://github.com/mdhender/cairnage/issues/157), [#158](https://github.com/mdhender/cairnage/issues/158), [#159](https://github.com/mdhender/cairnage/issues/159).

### ENTH / BEST: enter\_habitation / betrete\_Stadt

**Ported, always fails.**
Every attempt fails after the location and status checks.

```text
enter_habitation(<char./group>,<target habitation>[,<hide undesirable items?>,<pay tolls?>,<bribe amount to avoid toll payment>,<hide items to avoid toll payment?>,<bribe amount if entry denied>,<sneak if entry denied?>,<fight if entry denied?>,<fight if arrested?>,<urgent?>])
betrete_Stadt(<Char./Gruppe>,<Zielstadt>[,<verstecke unerwünschte Gegenstände?>,<zahle Zoll?>,<Bestechungssumme für Zollbeamte>,<verstecke Waren vor Zoll?>,<Bestechungssumme für Eintritt>,<notfalls hineinschleichen?>,<notfalls hineinkämpfen?>,<kämpfe bei Festnahme?>,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#96](https://github.com/mdhender/cairnage/issues/96).

### EQUP / AUSR: equip / ausrüste

**Ported, partly fails.**
A character's first equipment set is never created; magic item effects are inactive.

```text
equip(<character>,<combat equipment?>[,<clinch weapon>,<melee weapon>,<secondary melee weapon>,<ranged weapon>,<mount>,<armor item1>,<armor item2>,...])
ausrüste(<Charakter>,<Kampfausrüstung?>[,<Handgemengewaffe>,<Nahkampfwaffe>,<Nebenwaffe>,<Entfernungswaffe>,<Reittier>,<Rüstungsgegenstand1>,<Rüstungsgegenstand2>,...])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#140](https://github.com/mdhender/cairnage/issues/140), [#141](https://github.com/mdhender/cairnage/issues/141), [#145](https://github.com/mdhender/cairnage/issues/145).

### ESC / ENTK: escape / entkomme

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
escape(<character>[,<preparation days>,<urgent?>,<bribe amount>])
entkomme(<Charakter>[,<Vorbereitungstage>,<dringlich?>,<Bestechungssumme>])
```

Optional leading date offset, retries.
Costs 1 line.

### EXAB / UTGB: examine\_building / untersuche\_Gebäude

**Ported, always fails.**
Fails the location check even for a visible building.

```text
examine_building(<char./group>[,<target building>])
untersuche_Gebäude(<Char./Gruppe>[,<Zielgebäude>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#148](https://github.com/mdhender/cairnage/issues/148).

### EXAH / UTST: examine\_habitation / untersuche\_Stadt

**Ported, always fails.**
The same location check blocks the description and sightings.

```text
examine_habitation(<char./group>[,<target habitation>])
untersuche_Stadt(<Char./Gruppe>[,<Zielstadt>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95).

### EXAI / UTGE: examine\_item / untersuche\_Gegenstand

**Ported.**
Appraisals can mislead and the last step can overrun the time available.

```text
examine_item(<character>,<target item>[,<detailed?>])
untersuche_Gegenstand(<Charakter>,<Zielgegenstand>[,<detailliert?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#149](https://github.com/mdhender/cairnage/issues/149), [#150](https://github.com/mdhender/cairnage/issues/150).

### EXDU / ERVE: explore\_dungeon / erforsche\_Verlies

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
explore_dungeon(<char./group>,<target dungeon>[,<days>,<exit if time expires?>,<max danger level>,<parley possible?>,<steal treasures?>,<assassinate?>,<primary goal>,<primary object>,<secondary goal>,<secondary object>,<concise report?>])
erforsche_Verlies(<Char./Gruppe>,<Zielverlies>[,<Tage>,<Verlies verlassen nach Zeitlimit?>,<höchste Gefahrenstufe>,<Unterhaltungen möglich?>,<Schätze stehlen?>,<Meucheln?>,<Primärziel>,<Primäres Objekt>,<Sekundäres Ziel>,<Sekundäres Objekt>,<kurzer Bericht?>])
```

Optional leading date offset, retries.
Costs 1 line.

### EXIB / VEGE: exit\_building / verlasse\_Gebäude

**Ported, partly fails.**
Estate exits can fail after charging time.

```text
exit_building(<char./group>[,<target building>,<urgent?>])
verlasse_Gebäude(<Char./Gruppe>[,<Zielgebäude>,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#155](https://github.com/mdhender/cairnage/issues/155), [#158](https://github.com/mdhender/cairnage/issues/158).

### EXID / VEVE: exit\_dungeon / verlasse\_Verlies

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
exit_dungeon(<char./group>)
verlasse_Verlies(<Char./Gruppe>)
```

Optional leading date offset, retries.
Costs 1 line.

### EXIH / VEST: exit\_habitation / verlasse\_Stadt

**Ported, always fails.**
Every attempt fails; no one can leave a settlement.

```text
exit_habitation(<char./group>[,<urgent?>,<bribe amount to avoid tolls>,<sneak if leaving is denied?>,<fight is leaving is denied?>,<exit through port?>])
verlasse_Stadt(<Char./Gruppe>[,<dringlich?>,<Bestechungssumme zur Zollvermeidung>,<schleiche falls Ausgang verwehrt?>,<kämpfe falls Ausgang verwehrt?>,<durch Hafen verlassen?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#96](https://github.com/mdhender/cairnage/issues/96).

### FIND: find / finde

**Ported.**
Searches may need repeating because found locations are not always saved.
Soldier executors compile but cannot act.

```text
find(<char./group>,<target>[,<preparation days>,<search in habitations?>,<search in dungeons?>,<search in buildings?>])
finde(<Char./Gruppe>,<Ziel>[,<Vorbereitungstage>,<suche in Städten?>,<suche in Verliesen?>,<suche in Gebäuden?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#105](https://github.com/mdhender/cairnage/issues/105), [#152](https://github.com/mdhender/cairnage/issues/152).

### FOR / NAHR: forage / sammle\_Nahrung

**Ported.**
Outdoors only.
Soldiers in the group and direct subgroups take part; followers may refuse.

```text
forage(<char./group>[,<days doing this>,<urgent?>,<forage fields?>,<only legal game?>])
sammle_Nahrung(<Char./Gruppe>[,<Ausführungstage>,<dringlich?>,<ernte Felder ab?>,<nur legales Wild?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#124](https://github.com/mdhender/cairnage/issues/124), [#126](https://github.com/mdhender/cairnage/issues/126), [#142](https://github.com/mdhender/cairnage/issues/142).

### FREE / FREI: free / lasse\_frei

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
free(<character>,<target character or group>[,<urgent?>])
lasse_frei(<Charakter>,<Zielcharakter oder -gruppe>[,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

### HIRE / HEUE: hire / heuer\_an

**Ported.**
Offers an existing character monthly pay.
Generating a recruit by class is not supported.

```text
hire(<character>[,<target character>,<preparation days>,<urgent?>,<money amount>,<character class>,<character class level>])
heuer_an(<Charakter>[,<betroffener Charakter>,<Vorbereitungstage>,<dringlich?>,<Geldbetrag>,<Charakterklasse>,<Charakterklassenstufe>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#58](https://github.com/mdhender/cairnage/issues/58), [#64](https://github.com/mdhender/cairnage/issues/64), [#127](https://github.com/mdhender/cairnage/issues/127), [#163](https://github.com/mdhender/cairnage/issues/163), [#167](https://github.com/mdhender/cairnage/issues/167), [#206](https://github.com/mdhender/cairnage/issues/206).

### KIDN / ENTF: kidnap / entführe

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
kidnap(<char./group>,<target character>[,<preparation days>,<urgent?>,<enter target building?>,<bribe amount>])
entführe(<Char./Gruppe>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<betrete Zielgebäude?>,<Bestechungssumme>])
```

Optional leading date offset, retries.
Costs 1 line.

### MARK: market\_prices / Marktpreise

**Ported.**
Accuracy grows with trading skill; low accuracy can show 0.

```text
market_prices(<char./group>)
Marktpreise(<Char./Gruppe>)
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#104](https://github.com/mdhender/cairnage/issues/104), [#128](https://github.com/mdhender/cairnage/issues/128).

### MOV / BEW: move / bewege

**Ported.**
Compass steps 1 (north) to 8 (northwest), continued over later days.
Fords, tolls and special passages are not enforced.

```text
move(<char./group>,<step directions>[,<minimum speed>,<travel mode>,<enforce travel mode?>,<night travel?>,<prefer downstream?>,<prefer left stream?>,<use roads?>,<pay tolls?>])
bewege(<Char./Gruppe>,<Bewegungsrichtungen>[,<Minimalgeschwindigkeit>,<Fortbewegungsart>,<erzwinge Bewegungsart?>,<Nachtreise?>,<bevorzuge stromabwärts?>,<bevorzuge linken Flußarm?>,<benutze Straßen?>,<zahle Zoll?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#83](https://github.com/mdhender/cairnage/issues/83), [#113](https://github.com/mdhender/cairnage/issues/113), [#114](https://github.com/mdhender/cairnage/issues/114), [#115](https://github.com/mdhender/cairnage/issues/115), [#116](https://github.com/mdhender/cairnage/issues/116), [#117](https://github.com/mdhender/cairnage/issues/117), [#118](https://github.com/mdhender/cairnage/issues/118), [#119](https://github.com/mdhender/cairnage/issues/119), [#129](https://github.com/mdhender/cairnage/issues/129), [#130](https://github.com/mdhender/cairnage/issues/130), [#131](https://github.com/mdhender/cairnage/issues/131), [#132](https://github.com/mdhender/cairnage/issues/132), [#133](https://github.com/mdhender/cairnage/issues/133), [#134](https://github.com/mdhender/cairnage/issues/134), [#135](https://github.com/mdhender/cairnage/issues/135), [#136](https://github.com/mdhender/cairnage/issues/136), [#137](https://github.com/mdhender/cairnage/issues/137).

### MOVT / BEWZ: move\_to / bewege\_zu

**Ported.**
Straight-line travel to coordinates or to your own character, group or soldier unit.
Settlements, buildings, dungeons and estates are not valid targets.

```text
move_to(<char./group>,<target>[,<minimum speed>,<travel mode>,<enforce travel mode?>,<night travel?>,<prefer downstream?>,<prefer left stream?>,<use roads?>,<pay tolls?>])
bewege_zu(<Char./Gruppe>,<Ziel>[,<Minimalgeschwindigkeit>,<Fortbewegungsart>,<erzwinge Bewegungsart?>,<Nachtreise?>,<bevorzuge stromabwärts?>,<bevorzuge linken Flußarm?>,<benutze Straßen?>,<zahle Zoll?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#83](https://github.com/mdhender/cairnage/issues/83), [#114](https://github.com/mdhender/cairnage/issues/114), [#115](https://github.com/mdhender/cairnage/issues/115), [#116](https://github.com/mdhender/cairnage/issues/116), [#117](https://github.com/mdhender/cairnage/issues/117), [#118](https://github.com/mdhender/cairnage/issues/118), [#129](https://github.com/mdhender/cairnage/issues/129), [#130](https://github.com/mdhender/cairnage/issues/130), [#131](https://github.com/mdhender/cairnage/issues/131), [#133](https://github.com/mdhender/cairnage/issues/133), [#134](https://github.com/mdhender/cairnage/issues/134), [#135](https://github.com/mdhender/cairnage/issues/135), [#136](https://github.com/mdhender/cairnage/issues/136), [#137](https://github.com/mdhender/cairnage/issues/137).

### ODDJ / ARBT: odd\_jobs / Gelegenheitsarbeiten

**Ported, partly fails.**
Only the days argument is accepted; the illegal-job and urgent flags are rejected.

```text
odd_jobs(<character>[,<days>,<accept illegal job?>,<urgent?>])
Gelegenheitsarbeiten(<Charakter>[,<Tage>,<auch illegale Jobs?>,<dringlich?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#84](https://github.com/mdhender/cairnage/issues/84).

### PLND: plunder / plündern

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
plunder(<char./group/soldier unit>,<target char./group/building/estate/habitation>,<days doing this>[,<urgent?>,<make prisoners?>])
plündern(<Char./Gruppe/Soldateneinheit>,<target char./group/building/estate/habitation>,<days doing this>[,<urgent?>,<make prisoners?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

### QUQU / AUFT: query\_quest / erfrage\_Auftrag

**Ported, always fails.**
Every order with a target stops at the search for the target, so no quest is ever given.

```text
query_quest(<char./group>,<target character or building>[,<quest>])
erfrage_Auftrag(<Char./Gruppe>,<Zielcharakter oder -gebäude>[,<Auftrag>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203).

### REST / RUHE: rest / ruhe

**Ported.**
Recovers freshness for characters, groups and soldier units.
Does not deduct the requested time.

```text
rest(<char./group/soldier unit>[,<days>])
ruhe(<Char./Gruppe/Soldateneinheit>[,<Tage>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#30](https://github.com/mdhender/cairnage/issues/30), [#38](https://github.com/mdhender/cairnage/issues/38), [#39](https://github.com/mdhender/cairnage/issues/39), [#40](https://github.com/mdhender/cairnage/issues/40), [#42](https://github.com/mdhender/cairnage/issues/42).

### RSC / RETT: rescue / rette

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
rescue(<char./group>,<target character>[,<preparation days>,<urgent?>,<enter target?>,<bribe amount>])
rette(<Char./Gruppe>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<betrete Zielgebäude?>,<Bestechungssumme>])
```

Optional leading date offset, retries.
Costs 1 line.

### RVKN / ERWI: reveal\_knowledge / erzähle\_Wissen

**Ported, always fails.**
A target character or building of another position is refused and the order disappears from your report, because its text is missing.
Otherwise, after the preparation days, every order stops at the search for the target.

```text
reveal_knowledge(<character>,<target character or building>[,<preparation days>,<urgent?>,<keyword>])
erzähle_Wissen(<Charakter>,<Zielcharakter oder -gebäude>[,<Vorbereitungstage>,<dringlich?>,<Stichwort>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203), [#205](https://github.com/mdhender/cairnage/issues/205).

### SEDC / VRFÜ: seduce / verführe

**Ported, always fails.**
After the preparation days, every order stops at the search for the target, so nothing happens and no further time is used.
The checks before the search still apply and report their own failures.

```text
seduce(<character>,<target character>[,<preparation days>,<urgent?>,<money amount>,<only for enjoyment?>])
verführe(<Charakter>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<Geldbetrag>,<nur zum Spaß?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203).

### SELL / VERK: sell / verkaufe

**Ported.**
A completed sale reports half success; if merchants run out of cash the seller gets nothing.

```text
sell(<char./group>,<amount1>,<item1>[,<minimum price1>,<amount2>,<item2>,<minimum price2>,...])
verkaufe(<Char./Gruppe>,<Menge1>,<Gegenstand1>[,<Mindestpreis1>,<Menge2>,<Gegenstand2>,<Mindestpreis2>,...])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#88](https://github.com/mdhender/cairnage/issues/88), [#89](https://github.com/mdhender/cairnage/issues/89), [#90](https://github.com/mdhender/cairnage/issues/90), [#91](https://github.com/mdhender/cairnage/issues/91), [#92](https://github.com/mdhender/cairnage/issues/92), [#111](https://github.com/mdhender/cairnage/issues/111), [#112](https://github.com/mdhender/cairnage/issues/112), [#128](https://github.com/mdhender/cairnage/issues/128).

### SEND: send\_message / sende\_Nachricht

**Ported.**
Writing takes about half an hour and the messenger costs about 2 shillings; the letter arrives after a delay that grows with the distance.
A seal is used whenever its character is with the writer, whatever their position, and otherwise left off without a word.
In the wilderness a heraldry test decides whether the letter gets away at all, and from a dungeon no letter can be sent.

```text
send_message(<character>,<target>,<message>[,<seal of character>,[<send without seal?>])
sende_Nachricht(<Charakter>,<Ziel>,<persönliche Nachricht>[,<Siegel von Charakter>,<Senden ohne Siegel?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#200](https://github.com/mdhender/cairnage/issues/200), [#201](https://github.com/mdhender/cairnage/issues/201), [#202](https://github.com/mdhender/cairnage/issues/202).

### SPAC / SPAK: special\_action / spezielle\_Aktion

**Ported.**
Files a task for the GM, who decides the outcome between turns with the `gm` tool (see BETA.md).
The order stays pending until the GM completes the task, then takes its result and uses the rest of the day.
Only a character that isn't imprisoned, hospitalized, dead, enslaved or traveling can ask.
The original's bill for the GM's minutes is never written, so special actions cost nothing.

```text
special_action(<game world object>,<description>)
spezielle_Aktion(<Spielweltobjekt>,<Beschreibung>)
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#188](https://github.com/mdhender/cairnage/issues/188), [#189](https://github.com/mdhender/cairnage/issues/189).

### SPSO / TESO: split\_soldier\_unit / teile\_Soldateneinheit

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#177](https://github.com/mdhender/cairnage/issues/177)).
The 2008 source has no player routine for it, so the compiler checks the catalog syntax.

```text
split_soldier_unit(<soldier unit>,<amount to split off>[,<group to transfer to>,<urgent?>])
teile_Soldateneinheit(<Soldateneinheit>,<Anzahl abzutrennen>[,<Platzierungsgruppe>,<dringlich?>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

### SPY / SPIO: spy / spioniere

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
spy(<character>,<target>[,<preparation days>,<urgent?>,<enter target?>,<bribe amount>,<spying goal1>,<spying goal2>,...])
spioniere(<Charakter>,<betrete Zielgebäude>[,<Vorbereitungstage>,<dringlich?>,<betrete Zielgebäude?>,<Bestechungssumme>,<Spionageziel1>,<Spionageziel2>,...])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

### STEL: steal / stehle

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).
Syntax checks follow the original, which checks each amount followed by another argument as an item name ([#182](https://github.com/mdhender/cairnage/issues/182)).

```text
steal(<character>,<target>[,<preparation days>,<urgent?>,<bribe amount>,<amount>,<item>])
stehle(<Charakter>,<Ziel>[,<Vorbereitungstage>,<dringlich?>,<Bestechungsgeld>,<Menge>,<Gegenstand>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

### STRP / PLGF: strip\_prisoner / plündere\_Gefangene

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
strip_prisoner(<char./group>,<target character or group>)
plündere_Gefangene(<Char./Gruppe>,<Zielcharakter oder -gruppe>)
```

Optional leading date offset, retries.
Costs 1 line.

### TEAC / LEHR: teach / lehre

**Ported, partly fails.**
The teacher spends the day, but named instruction fails before payment.

```text
teach(<character>,<skill or language>[,<days>,<salary>,<pupil number restriction>,<pupil1>,<pupil2>,...])
lehre(<Charakter>,<Fertigkeit oder Sprache>[,<Vorbereitungstage>,<Lohn>,<Beschränkung der Schüleranzahl>,<Schüler1>,<Schüler2>,...])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#169](https://github.com/mdhender/cairnage/issues/169), [#170](https://github.com/mdhender/cairnage/issues/170), [#171](https://github.com/mdhender/cairnage/issues/171).

### THRT / DROH: threaten / bedrohe

**Ported, always fails.**
After the preparation days, every order stops at the search for the target, so nothing happens and no further time is used.
The checks before the search still apply and report their own failures.

```text
threaten(<character>,<target character>[,<preparation days>,<urgent?>,<money amount>])
bedrohe(<Charakter>,<betroffener Charakter>[,<Vorbereitungstage>,<dringlich?>,<Geldbetrag>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#203](https://github.com/mdhender/cairnage/issues/203).

### TRN: train / trainiere

**Ported, partly fails.**
Self-study works; lessons from a named teacher or guild never start.

```text
train(<char./group/soldier unit>,<skill or language>[,<teacher>,<training days>,<as pure training time?>,<maximum salary>])
trainiere(<Char./Gruppe/Soldateneinheit>,<Fertigkeit oder Sprache>[,<Lehrer>,<Trainingstage>,<als reine Trainingstage?>,<maximaler Lohn>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#169](https://github.com/mdhender/cairnage/issues/169), [#170](https://github.com/mdhender/cairnage/issues/170), [#171](https://github.com/mdhender/cairnage/issues/171).

### TRWO / BEWU: treat\_wounds / behandle\_Wunden

**Ported, always fails.**
The location check fails before first aid, even in the same place.

```text
treat_wounds(<character>,<target character or group>[,<days doing this>])
behandle_Wunden(<Charakter>,<Zielcharakter oder -gruppe>[,<Ausführungstage>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#168](https://github.com/mdhender/cairnage/issues/168).

### VBUI / BGEB: visit\_building / besuche\_Gebäude

**Ported, always fails.**
Direct visits fail the location check before any service or fee.
Use ENTB instead.

```text
visit_building(<char./group>,<target building>[,<days doing this>,<urgent?>,<demand magic service?>,<money amount>])
besuche_Gebäude(<Char./Gruppe>,<Zielgebäude>[,<Ausführungstage>,<dringlich?>,<verlange magischen Dienst?>,<Geldbetrag>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#159](https://github.com/mdhender/cairnage/issues/159).

### VTAV / BTAV: visit\_taverns / besuche\_Tavernen

**Ported, partly fails.**
Works with the tavern left blank; a named tavern fails and the spending limit is ignored.

```text
visit_taverns(<char./group>[,<target tavern>,<days doing this>,<urgent?>,<money amount>,<rumor significance>])
besuche_Tavernen(<Char./Gruppe>[,<bestimmte Taverne>,<Ausführungstage>,<dringlich?>,<Geldbetrag>,<Gerüchtebedeutung>])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#153](https://github.com/mdhender/cairnage/issues/153), [#160](https://github.com/mdhender/cairnage/issues/160), [#161](https://github.com/mdhender/cairnage/issues/161).

### Organizational actions

### ADTY / APFL: assign\_duty / auferlege\_Pflicht

**Ported, always fails.**
Every order with a target stops at the search for the target, so no duty is ever assigned and no time is used.
Without a target it fails with "no target", and without a duty type it fails with a warning only.
Area targets can't be named here.

```text
assign_duty(<char./group>,<target>,<duty type>[,<follow target?>])
auferlege_Pflicht(<Char./Gruppe>,<Ziel>,<Pflichttyp>[,<folge Ziel?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#95](https://github.com/mdhender/cairnage/issues/95), [#196](https://github.com/mdhender/cairnage/issues/196).

### APLD / BEAN: appoint\_leader / bestimme\_Anführer

**Ported.**
The group can vote to keep even a departed leader.

```text
appoint_leader(<group>,<new leading character>[,<urgent?>])
bestimme_Anführer(<Gruppe>,<neuer Anführer>[,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#162](https://github.com/mdhender/cairnage/issues/162).

### CALL / MOBI: call\_to\_arms / Mobilmachung

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#180](https://github.com/mdhender/cairnage/issues/180)).
The 2008 source has no player routine for it, so the compiler checks the catalog syntax.

```text
call_to_arms(<target estate/habitation/region>[,<troops amount>,<urgent?>])
Mobilmachung(<Ziellandgut/-stadt/-region>[,<Truppenzahl>,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

### CGRP / EGRP: create\_group / erschaffe\_Gruppe

**Ported, partly fails.**
Founds a group at the character's location.
Explicit locations and names over 70 characters are not supported.

```text
create_group(<character>[,<group name>,<location>])
erschaffe_Gruppe(<Charakter>[,<Gruppenname>,<Aufenthaltsort>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#98](https://github.com/mdhender/cairnage/issues/98), [#99](https://github.com/mdhender/cairnage/issues/99), [#103](https://github.com/mdhender/cairnage/issues/103).

### COSO / VESO: combine\_soldier\_units / vereinige\_Soldateneinheiten

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#179](https://github.com/mdhender/cairnage/issues/179)).
The 2008 source has no player routine for it, so the compiler checks the catalog syntax.

```text
combine_soldier_units(<soldier unit>,<own soldier unit>)
vereinige_Soldateneinheiten(<Soldateneinheit>,<eigene Soldateneinheit>)
```

Optional leading date offset, retries.
Costs 1 line.

### DGRP / LGRP: dissolve\_group / löse\_Gruppe\_auf

**Ported.**
Empty subgroups and their stores disappear too.

```text
dissolve_group(<group>)
löse_Gruppe_auf(<Gruppe>)
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#166](https://github.com/mdhender/cairnage/issues/166).

### JOGR / TGRU: join\_group / trete\_Gruppe\_bei

**Ported, partly fails.**
Joins a group at the same place.
Hidden groups, fleets and spirit space are not supported.

```text
join_group(<character>,<target group>[,<urgent?>,<as leader?>])
trete_Gruppe_bei(<Charakter>,<Zielgruppe>[,<dringlich?>,<als Anführer?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#100](https://github.com/mdhender/cairnage/issues/100), [#103](https://github.com/mdhender/cairnage/issues/103).

### LEGR / VGRU: leave\_group / verlasse\_Gruppe

**Ported.**
The original's loyalty check never runs.

```text
leave_group(<character>[,<group being left>,<urgent?>])
verlasse_Gruppe(<Charakter>[,<Gruppe zu verlassen>,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#97](https://github.com/mdhender/cairnage/issues/97), [#103](https://github.com/mdhender/cairnage/issues/103).

### RDTY / EPFL: relieve\_duty / entlasse\_von\_Pflicht

**Ported, partly fails.**
Clears a character's current duty when you name that duty, for example `relieve_duty(c#100001,"to guard")`.
Leaving the duty type out fails without a report, and a group's duty can never be cleared.
It uses no time.

```text
relieve_duty(<char./group>[,<duty type>])
entlasse_von_Pflicht(<Char./Gruppe>[,<Pflichttyp>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#197](https://github.com/mdhender/cairnage/issues/197), [#198](https://github.com/mdhender/cairnage/issues/198), [#199](https://github.com/mdhender/cairnage/issues/199).

### REAO / WIAB: revoke\_all\_orders / widerrufe\_alle\_Befehle

**Ported.**
Cancels your position's queued orders dated from the first date through the second (by default, everything before today).
Revoked orders stop, and orders queued after this one are left alone.
It has no executor, runs without using anyone's time, and counts finished orders in its report as well.

```text
revoke_all_orders([<until order date>,<from order date>])
widerrufe_alle_Befehle([<bis Befehlsdatum>,<von Befehlsdatum>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#185](https://github.com/mdhender/cairnage/issues/185).

### REOR / WIBE: revoke\_orders / widerrufe\_Befehl

**Ported.**
Cancels the queued orders dated from the first date through the second (by default, everything before today).
Only the owner is checked; the executor needn't have time left.
It cancels matching orders for every executor of your position, not just the one named.

```text
revoke_orders(<char./group>[,<until order date>,<from order date>,<include group members?>,<include subgroups?>])
widerrufe_Befehl(<Char./Gruppe>[,<bis Befehlsdatum>,<von Befehlsdatum>,<auch für Gruppenmitglieder?>,<auch für Untergruppen?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#183](https://github.com/mdhender/cairnage/issues/183), [#184](https://github.com/mdhender/cairnage/issues/184).

### SEFG / EGRU: separate\_from\_group / entferne\_von\_Gruppe

**Ported, partly fails.**
Detaches a subgroup from its parent and moves it to the parent's location, at 10 minutes of the working day per direct member.
A named parent group only counts when `<urgent?>` follows it; otherwise the group's own parent is used.

```text
separate_from_group(<group>[,<parent group>,<urgent?>])
entferne_von_Gruppe(<Gruppe>[,<Obergruppe>,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#186](https://github.com/mdhender/cairnage/issues/186), [#187](https://github.com/mdhender/cairnage/issues/187).

### SETA: set\_account\_parameter / setze\_Kontoparameter

**Ported, always fails.**
The first argument is your position number; another number is refused.
For your own position every order ends in an error with no report text, and nothing changes.

```text
set_account_parameter(<executor>,<parameter type1>,<parameter value1>,...)
setze_Kontoparameter(<Ausführender>,<Parametertyp1>,<Parameterwert1>,...)
```

Costs 1 line.

Open issues: [#195](https://github.com/mdhender/cairnage/issues/195).

### SETC: set\_character\_parameter / setze\_Charakterparameter

**Ported, partly fails.**
Sets one or more of a living character's settings, given as pairs of a field number and a value.
The catalog's `$` constants aren't supported: give the number, and `True` or `False` (or 1 and 0) for yes/no fields.
Each pair is reported; the order is fully successful only if every pair is valid, and it uses no time.

| Field | Setting | Value |
| ----- | ------- | ----- |
| 1–7 | Use appellation in name, appellation as prefix, first name, family name, origin, title, title as prefix | yes/no |
| 8, 9 | Detailed play, detailed report | yes/no |
| 10, 11 | Familiar transfers spells, abilities | yes/no |
| 12 | Travel incognito | yes/no |
| 13 | Accept items from strangers | yes/no |
| 14 | Stealth | 0 to 1 |
| 15 | Title of choice | title number or name the character holds |
| 16 | Combat tactic | number or name |

An invalid value keeps the old setting and is reported as the opposite of it.
Choosing no title (15, 0) ends the order with no report text.

```text
set_character_parameter(<character>,<parameter type1>,<parameter value1>,...)
setze_Charakterparameter(<Charakter>,<Parametertyp1>,<Parameterwert1>,...)
```

Optional leading date offset.
Costs 1 line.

Open issues: [#190](https://github.com/mdhender/cairnage/issues/190), [#191](https://github.com/mdhender/cairnage/issues/191), [#192](https://github.com/mdhender/cairnage/issues/192), [#193](https://github.com/mdhender/cairnage/issues/193).

### SETG: set\_group\_parameter / setze\_Gruppenparameter

**Ported, partly fails.**
Sets a group's settings, given as field number and value pairs like SETC.

| Field | Setting | Value |
| ----- | ------- | ----- |
| 1, 2 | Strategy, default strategy | number or name |
| 3 | Combat tactic | number; an unknown one is reported but not stored |
| 4 | Stealth | 0 to 1 |
| 5–7 | Accept characters, items, soldiers from strangers | yes/no |
| 8, 9 | Minimum and maximum size of hostile groups | number; the minimum can't exceed the maximum |
| 10 | Accept an honor duel | yes/no |
| 11, 12 | English and German group name | text |
| 13 | Operational feint | number or name |

Give sizes as plain numbers: quoted sizes compare as text.

```text
set_group_parameter(<group>,<parameter type1>,<parameter value1>,...)
setze_Gruppenparameter(<Gruppe>,<Parametertyp1>,<Parameterwert1>,...)
```

Optional leading date offset.
Costs 1 line.

Open issues: [#190](https://github.com/mdhender/cairnage/issues/190), [#191](https://github.com/mdhender/cairnage/issues/191), [#192](https://github.com/mdhender/cairnage/issues/192).

### SETP: set\_position\_parameter / setze\_Positionsparameter

**Ported, partly fails.**
Sets your position's settings, given as field number and value pairs, and reports them in the position's own section.
For example, `set_position_parameter(6,1)` switches your reports to German, starting with that day's report.

| Field | Setting | Value |
| ----- | ------- | ----- |
| 1 | Holiday replacement player | checked against maps instead of accounts, so it can't be set |
| 2, 3 | Report and move mailing mode | number or name |
| 4 | Compression format | number or name |
| 5 | Password-protect compressed files | yes/no |
| 6 | Reports in German | yes/no |
| 7 | Default retries | number |
| 8 | Default order urgency | yes/no |
| 9 | Default map | number or name |
| 10–12 | Translate messages, numeric report, show compiler report | yes/no |
| 13–18 | Show position, character, building, habitation, estate, group data | yes/no |
| 19, 20 | Group events by object, sort objects by ID | yes/no |

```text
set_position_parameter(<parameter type1>,<parameter value1>,...)
setze_Positionsparameter(<Parametertyp1>,<Parameterwert1>,...)
```

Costs 1 line.

Open issues: [#190](https://github.com/mdhender/cairnage/issues/190), [#191](https://github.com/mdhender/cairnage/issues/191), [#192](https://github.com/mdhender/cairnage/issues/192), [#194](https://github.com/mdhender/cairnage/issues/194).

### SWPG / WEOB: switch\_parent\_group / wechsle\_Obergruppe

**Ported.**
Checks neither distance nor consent and can create a parent cycle.

```text
switch_parent_group(<group>,<new parent group>[,<urgent?>])
wechsle_Obergruppe(<Gruppe>,<Obergruppe>[,<dringlich?>])
```

Optional leading date offset, retries.
Costs 1 line.

Open issues: [#102](https://github.com/mdhender/cairnage/issues/102), [#164](https://github.com/mdhender/cairnage/issues/164).

### TACT / TAKT: set\_tactic / bestimme\_Taktik

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#181](https://github.com/mdhender/cairnage/issues/181)).

```text
set_tactic(<character>,<tactic>[,<group>,<pretended tactic>,<desperation tactic>,<hide true tactic?>,<late desperation tactic>])
bestimme_Taktik(<Charakter>,<Taktik>[,<Gruppe>,<vorgetäuschte Taktik>,<Verzweiflungstaktik>,<verstecke wahre Taktik?>,<späte Verzeiflungstaktik>])
```

Optional leading date offset, retries.
Costs 1 line.

### TRIT / ÜBGE: transfer\_item / übergebe\_Gegenstand

**Ported.**
Transfers between your characters and groups at the same place; time per item type is checked but not deducted.

```text
transfer_item(<game world object>,<recipient>,[<urgent?>],<amount1>, <item1>[,<amount2>,<item2>,...])
übergebe_Gegenstand(<Spielweltobjekt>,<Empfänger>,[<dringlich?>],<Menge1>,<Gegenstand1>[,<Menge2>,<Gegenstand2>,...])
```

Optional leading date offset, retries, repeats.
Costs 1 line.

Open issues: [#120](https://github.com/mdhender/cairnage/issues/120), [#121](https://github.com/mdhender/cairnage/issues/121), [#122](https://github.com/mdhender/cairnage/issues/122), [#126](https://github.com/mdhender/cairnage/issues/126), [#147](https://github.com/mdhender/cairnage/issues/147).

### TRSO / ÜBSO: transfer\_soldier\_unit / übergebe\_Soldateneinheit

**No-op this round.**
It compiles and charges its line cost, then finishes unsuccessfully on its first attempt without using time and reports that it isn't available in this round ([#178](https://github.com/mdhender/cairnage/issues/178)).
The 2008 source has no player routine for it, so the compiler checks the catalog syntax.

```text
transfer_soldier_unit(<soldier unit>,<target group>[,<urgent?>,<switch owner?>])
übergebe_Soldateneinheit(<Soldateneinheit>,<Zielgruppe>[,<dringlich?>,<Besitzer wechseln?>])
```

Optional leading date offset, retries.
Costs 1 line.

// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func init() {
	playerActions["CHAT"] = playerAction{routine: "myr_CHAT", kinds: []int{restCharacter}, params: chatParams, maxParams: -1, run: soloAction((*simulation).chat)}
}

// myr_CHAT compilation (morg_player_order_code:2493–2501): target,
// preparation days, urgency, print_ids and any number of keywords.
func chatParams(args []argument) bool {
	if len(args) > 0 && !chatTargetSyntax(args[0]) {
		return false
	}
	return checkNumber(args, 1, true, true, false) && checkBool(args, 2, true) && checkBool(args, 3, true)
}

// GOB_by_Name with b_syntax_check_only and b_zero_is_ok
// (morg_player_order_execution:1705–1791). A type prefix is accepted
// here; at execution an unknown prefix finds no character.
func chatTargetSyntax(a argument) bool {
	text := strings.TrimSpace(a.text)
	if n, err := strconv.ParseFloat(text, 64); text == "" || err == nil && n == 0 {
		return true
	}
	if _, name, ok := strings.Cut(text, "#"); ok {
		text = name
	}
	return strings.TrimSpace(text) != ""
}

type chatPerson struct {
	id, position, sex, greeting, background, axis int
	exists, dead, imprisoned, hospitalized        bool
	enslaved, separated, materializing, illusion  bool
	fleet                                         bool
	point, intelligence                           float64
	en, de                                        string
	exec                                          executor
	loc                                           chatPlace
}

func (s *simulation) chatLoad(ctx context.Context, id int) (chatPerson, error) {
	p := chatPerson{id: id, exec: executor{kind: restCharacter, id: id}}
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dd_current_health,0)<=0,db_imprisoned,db_hospitalized,db_enslaved,db_separated_soul,
 db_soul_materializing,db_illusion,db_is_fleet,coalesce(fi_sex,0),coalesce(fi_greeting_text,0),coalesce(fi_background_text,0),
 coalesce(iif(db_separated_soul,dy_soul_half_axis,dy_half_axis),0),coalesce(iif(db_separated_soul,dd_soul_traverse_point,dd_traverse_point),0),
 coalesce(dn_intelligence,3),
 coalesce(nullif(cf_name_presented,''),concat_ws(' ',ds_first_name,ds_family_name)),
 coalesce(nullif(cf_name_presented_german,''),concat_ws(' ',ds_first_name,ds_family_name))
 FROM tkey_character WHERE id_character=? AND id_character>0`, id).
		Scan(&p.dead, &p.imprisoned, &p.hospitalized, &p.enslaved, &p.separated, &p.materializing, &p.illusion, &p.fleet,
			&p.sex, &p.greeting, &p.background, &p.axis, &p.point, &p.intelligence, &p.en, &p.de)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.exists = true
	if p.position, err = s.restOwner(ctx, p.exec); err != nil {
		return p, err
	}
	if _, err = s.restArea(ctx, &p.exec); err != nil {
		return p, err
	}
	p.loc, err = s.chatLocationOf(ctx, chatPlace{kind: restCharacter, id: id})
	return p, err
}

// chatTalk is the outcome of Ensure_Correct_Action_Parameters, Find_Main
// and the language test, decided before anything is written.
type chatTalk struct {
	missing, same, actorDead, targetDead bool
	blocked                              int // Find_Main's own Ensure: 8190, 8204 or 8197
	stop, unsupported                    string
	find                                 chatFind
	elsewhere                            bool // Check_Same_Physical_Location failed
	understood                           bool
}

var chatUnsupported = map[string][2]string{
	"hidden":   {"CHAT cannot search for a target who may be hidden yet.", "CHAT kann noch nicht nach einem möglicherweise verborgenen Ziel suchen."},
	"subarea":  {"CHAT cannot walk to a target elsewhere in the area yet.", "CHAT kann noch nicht zu einem Ziel an anderer Stelle des Gebiets gehen."},
	"fleet":    {"CHAT does not support fleets yet.", "CHAT unterstützt noch keine Flotten."},
	"keywords": {"CHAT does not support keywords yet.", "CHAT unterstützt noch keine Stichworte."},
	"trusted":  {"CHAT with characters of the same position or an information alliance is not supported yet.", "CHAT mit Charakteren derselben Position oder eines Informationsbündnisses wird noch nicht unterstützt."},
	"rumors":   {"CHAT with a target who can tell rumors is not supported yet.", "CHAT mit einem Ziel, das Gerüchte erzählen kann, wird noch nicht unterstützt."},
	"stories":  {"CHAT while the speaker knows stories is not supported yet.", "CHAT wird noch nicht unterstützt, solange der Sprecher Geschichten kennt."},
}

func (t chatTalk) failed() bool {
	return t.missing || t.same || t.actorDead || t.targetDead || t.blocked > 0 || t.find.status != chatFindFound || t.elsewhere
}

// myr_CHAT (morg_player_order_code:2454–2570) and Chat
// (msim_character_actions_information:5326–5501) for a named target.
func (s *simulation) chat(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	feedback := func(en, de string) (orderResult, error) {
		err := s.actionFeedback(ctx, o, &r, en, de)
		return r, err
	}
	who, err := s.lookupActor(ctx, o, args[1:])
	if err != nil {
		return r, err
	}
	// GOB_by_Name returns no object for a missing or unknown name, and
	// Chat then talks to a generic inhabitant (Random_Character_Profession,
	// Understand_Others_Level_GOL, Get_Regional_Rumors), which is not ported.
	if who.kind != restCharacter {
		return feedback("CHAT requires a known target character; talking to locals is not supported yet.",
			"CHAT erfordert einen bekannten Zielcharakter; Gespräche mit Einheimischen werden noch nicht unterstützt.")
	}
	actor, err := s.chatLoad(ctx, p.id)
	if err != nil {
		return r, err
	}
	target, err := s.chatLoad(ctx, who.id)
	if err != nil {
		return r, err
	}
	talk, err := s.chatAssess(ctx, actor, target)
	if err != nil {
		return r, err
	}
	keywords := len(args) > 5
	if talk.stop == "" && !talk.failed() && talk.understood {
		// These lists need Dislike_Level, Filter_Rumors, Loyalty_Check,
		// Understand_Story and the keyword handlers (:3955–4965).
		trusted, err := s.chatTrust(ctx, actor, target)
		if err != nil {
			return r, err
		}
		var rumors, stories bool
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_rumor WHERE fi_character=? AND fi_secrecy_level<=0),
 EXISTS(SELECT 1 FROM trel_character_x_story WHERE fi_character=? AND NOT db_momentarily_forgotten AND fi_secrecy_level<=0)`, target.id, actor.id).Scan(&rumors, &stories)
		if err != nil {
			return r, err
		}
		switch {
		case keywords:
			talk.unsupported = "keywords"
		case trusted:
			talk.unsupported = "trusted"
		case rumors:
			talk.unsupported = "rumors"
		case stories:
			talk.unsupported = "stories"
		}
	}
	if talk.stop == "" && talk.unsupported != "" {
		text := chatUnsupported[talk.unsupported]
		return feedback(text[0], text[1])
	}
	// Preparation_Days_Over (morg_player_order_execution:288).
	over, days, dTime := preparationOver(&r, p.time, optionalFloat(args, 2, 1))
	if !over {
		r.status = 4
		err = s.reduceTime(ctx, []restMember{p}, dTime-days, p.time, r.status)
		return r, err
	}
	if err := s.restLink(ctx, o, &r, true); err != nil { // Get_Current_Orders_Report
		return r, err
	}
	if talk.stop != "" {
		panic(talk.stop)
	}
	left := days
	r.status, err = s.chatTalk(ctx, o, &r, actor, target, talk, &left)
	if err != nil {
		return r, err
	}
	err = s.reduceTime(ctx, []restMember{p}, dTime-left, p.time, r.status)
	return r, err
}

// Ensure_Correct_Action_Parameters (mstd_character_actions_check:1164) with
// Chat's parameters, then Check_Same_Physical_Location (:880).
func (s *simulation) chatAssess(ctx context.Context, actor, target chatPerson) (chatTalk, error) {
	var t chatTalk
	if !target.exists {
		t.missing = true // Check_GOB_OK: GOB_Exists fails before any other test
		return t, nil
	}
	t.same = actor.id == target.id
	// Check_Constellation_Of_Spheres (:600) tests the acting GOB for the
	// target's spirit space too, so only the actor's space can stop (#108).
	spirit, err := s.restSpirit(ctx, actor.exec, 0)
	if err != nil {
		return t, err
	}
	if spirit {
		t.stop = "Check_Constellation_Of_Spheres: spirit space"
		return t, nil
	}
	if actor.illusion || target.illusion || target.separated && !target.materializing {
		t.stop = "Check_Constellation_Of_Spheres: no material body"
		return t, nil
	}
	t.actorDead, t.targetDead = actor.dead, target.dead
	if t.same || t.actorDead || t.targetDead {
		return t, nil
	}
	// Find_Main's own Ensure forbids an imprisoned, hospitalized or enslaved
	// searcher. Check_All_Parameters keeps the text of the last failure.
	for _, c := range []struct {
		on   bool
		text int
	}{{actor.imprisoned, 8190}, {actor.hospitalized, 8204}, {actor.enslaved, 8197}} {
		if c.on {
			t.blocked = c.text
		}
	}
	if t.blocked > 0 {
		return t, nil
	}
	if t.find, err = s.chatFindTarget(ctx, actor, target, actor.position); err != nil {
		return t, err
	}
	if t.find.unsupported != "" {
		t.unsupported = t.find.unsupported
		return t, nil
	}
	if t.find.status != chatFindFound {
		return t, nil
	}
	from, err := s.chatPhysicalOf(ctx, chatPlace{kind: restCharacter, id: actor.id})
	if err != nil {
		return t, err
	}
	to, err := s.chatPhysicalOf(ctx, chatPlace{kind: restCharacter, id: target.id})
	if err != nil {
		return t, err
	}
	if from != to {
		t.elsewhere = true
		return t, nil
	}
	if target.loc.kind == chatArea {
		a, err := s.chatSubarea(ctx, chatPlace{kind: restCharacter, id: actor.id})
		if err != nil {
			return t, err
		}
		b, err := s.chatSubarea(ctx, chatPlace{kind: restCharacter, id: target.id})
		if err != nil {
			return t, err
		}
		switch {
		case a.fleet || b.fleet:
			t.unsupported = "fleet"
		case !chatSameSubarea(a, b):
			// Movement_Main toward the target's subarea location.
			t.unsupported = "subarea"
		}
		if t.unsupported != "" {
			return t, nil
		}
	}
	level, err := s.chatUnderstanding(ctx, actor, target)
	t.understood = level >= .5 // cd_LEVEL_OF_UNDERSTANDING_NEEDED_TO_COMMINUCATE
	return t, err
}

// Chat_Trust_In_Other (msim_character_actions_information:3889):
// Belongs_to_Same_Game_Position or a common information alliance
// (Belongs_to_Same_Alliance, mstd_alliance:270).
func (s *simulation) chatTrust(ctx context.Context, actor, target chatPerson) (bool, error) {
	if actor.position != 0 && actor.position == target.position {
		return true, nil
	}
	var allied bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_character a JOIN tkey_character b ON b.id_character=?2
 JOIN tkey_alliance x ON x.id_alliance IN (a.fi_primary_political_affiliation,a.fi_secondary_political_affiliation)
 AND x.id_alliance IN (b.fi_primary_political_affiliation,b.fi_secondary_political_affiliation)
 WHERE a.id_character=?1 AND x.id_alliance>0 AND x.db_information_cooperation)`, target.id, actor.id).Scan(&allied)
	return allied, err
}

// chatGetText is Get_Text: it counts the use and warns on unknown texts.
func (s *simulation) chatGetText(ctx context.Context, id int) (string, string) {
	var en, de string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&en, &de)
	if err != nil {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
	}
	return en, de
}

// chatAdd is Add_Text_to_Report for any report.
func (s *simulation) chatAdd(ctx context.Context, report int, en, de string) error {
	if en == "" && de == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tdta_report SET dm_text=coalesce(dm_text||char(10),'')||?,dm_text_german=coalesce(dm_text_german||char(10),'')||? WHERE id_report=?`, en, de, report)
	return err
}

// chatSay adds Fill_Template_Text_List(Get_Text(Random_Select(first..first+n-1))).
func (s *simulation) chatSay(ctx context.Context, report, first, n int, en, de []any) error {
	id := first
	if n > 1 {
		id += int(s.random.Float64() * float64(n))
	}
	text, german := s.chatGetText(ctx, id)
	return s.chatAdd(ctx, report, s.fillTemplate(ctx, text, false, en), s.fillTemplate(ctx, german, true, de))
}

// Name_Of for the location in Leading_Sentence_For_User_Error.
func (s *simulation) chatPlaceName(ctx context.Context, g chatPlace) (string, string, error) {
	var en, de string
	var err error
	switch g.kind {
	case chatArea: // Area_Name with gci_AREA_NAME_WITH_MAP_NAME
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_map_name),''),coalesce(max(ds_map_name_german),'') FROM tkey_map WHERE id_map=?`, g.id).Scan(&en, &de)
		coords := fmt.Sprintf(" (%d/%d)", g.x, g.y)
		return en + coords, de + coords, err
	case chatHabitat:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_habitation_name),'') FROM tkey_habitation WHERE id_habitation=?`, g.id).Scan(&en)
		return en, en, err
	case chatBuilding:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_building_name),''),coalesce(max(ds_building_name_german),'') FROM tkey_building WHERE id_building=?`, g.id).Scan(&en, &de)
	case chatDungeon:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_dungeon_name),''),coalesce(max(ds_dungeon_name_german),'') FROM tkey_dungeon WHERE id_dungeon=?`, g.id).Scan(&en, &de)
	}
	return en, de, err
}

// Check_GOB_OK (mstd_character_actions_check:285) hides the names of
// other positions' characters behind "this character".
func (s *simulation) chatTargetName(ctx context.Context, position int, target chatPerson) (string, string, error) {
	if target.exists && target.position == position {
		return target.en, target.de, nil
	}
	var en, de string
	var gender int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_game_object_name),'thing'),coalesce(max(ds_game_object_name_german),'Sache'),coalesce(max(fi_name_gender_german),1)
 FROM tfix_game_object WHERE id_game_object=6`).Scan(&en, &de, &gender)
	// Demonstrative_Pronoun (mstd_grammar:178), nominative singular.
	pronoun := map[int]string{1: "diese", 2: "dieser", 3: "dieses"}[gender]
	return "this " + en, pronoun + " " + de, err
}

// chatUnopposed is Unopposed_Skill_Test_Prob (mstd_character:586).
func chatUnopposed(skill, test float64) float64 {
	return .5 + math.Atan((skill-test+1)*math.Tan(1.4*math.Pi))/math.Pi
}

// Number_Description (mstd_string_and_text:1225) for counts.
func chatNumber(n int, german bool) string {
	words := []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	if german {
		// Chat_Tell_From_List passes "einem" as the zero word.
		words = []string{"einem", "ein", "zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht", "neun", "zehn", "elf", "zwölf"}
	}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

// Decrease_Time_For_Telling_Story (:3921): two seconds per character.
func chatTellingTime(en, de string) float64 {
	return float64(max(utf8.RuneCountInString(en), utf8.RuneCountInString(de))) * 2 / 86400
}

// chatTalk writes what Chat does once the preparation is over. left is
// Chat's ByRef d_days, the accumulated time it may still use.
func (s *simulation) chatTalk(ctx context.Context, o executionOrder, r *orderResult, actor, target chatPerson, t chatTalk, left *float64) (int, error) {
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 0, err
	}
	targetEn, targetDe, err := s.chatTargetName(ctx, o.position, target)
	if err != nil {
		return 0, err
	}
	// Leading_Sentence_For_User_Error (morg_player_order_execution:2130).
	var lead string
	var leadDe string
	{
		var desc, beschreibung string
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_order_description),''),coalesce(max(ds_order_description_german),'') FROM tfix_order WHERE id_order_code=?`, o.code).Scan(&desc, &beschreibung)
		if err != nil {
			return 0, err
		}
		lead = s.fillTemplate(ctx, desc, false, []any{actor.en, targetEn})
		leadDe = s.fillTemplate(ctx, beschreibung, true, []any{actor.de, targetDe})
		place, err := s.chatPhysicalOf(ctx, chatPlace{kind: restCharacter, id: actor.id})
		if err != nil {
			return 0, err
		}
		if chatPhysical(place.kind) {
			en, de, err := s.chatPlaceName(ctx, place)
			if err != nil {
				return 0, err
			}
			lead = s.fillTemplate(ctx, "<#1> in <#2>", false, []any{lead, en})
			leadDe = s.fillTemplate(ctx, "in <#2> <#1>", true, []any{leadDe, de})
		}
	}
	// Local_Add_Text_To_Report: the leading sentence once per Ensure call.
	added := false
	fail := func(id int, en, de string) error {
		if !added {
			added = true
			if err := s.chatSay(ctx, r.report, 90, 1, []any{date, lead}, []any{datum, leadDe}); err != nil {
				return err
			}
		}
		return s.chatSay(ctx, r.report, id, 1, []any{en}, []any{de})
	}
	if t.missing {
		return 2, fail(1929, targetEn, targetDe) // cl_TEXT_WRONG_GAME_OBJECT_TYPE_AS_TARGET
	}
	for _, f := range []struct {
		on     bool
		id     int
		en, de string
	}{{t.same, 8110, actor.en, actor.de}, {t.actorDead, 8182, actor.en, actor.de}, {t.targetDead, 8182, targetEn, targetDe}} {
		if f.on {
			if err := fail(f.id, f.en, f.de); err != nil {
				return 0, err
			}
		}
	}
	if added {
		return 2, nil
	}
	if t.blocked > 0 {
		// Find_Main's Ensure reports first, then the outer one adds 1935.
		if err := fail(t.blocked, actor.en, actor.de); err != nil {
			return 0, err
		}
		added = false
		return 2, fail(1935, targetEn, targetDe)
	}
	if t.find.all {
		*left = 0
	} else {
		*left -= 5. / 1440 // cd_TIME_FOR_NEARLY_TRIVIAL_CASES
	}
	if t.find.region {
		err := s.chatSay(ctx, r.report, 9006, 2, []any{"the whole region"}, []any{"die ganze Gegend"})
		if err != nil {
			return 0, err
		}
	}
	if t.find.status == chatFindFound {
		// Find_Main evaluates CBool(v_found_entry) for a missing Variant before
		// Save_Knowledge_Of_Location: Type mismatch, so nothing is saved (#105).
		s.record(ctx, true, "msim_find: Find_Main", "Type mismatch")
	}
	if t.find.status != chatFindFound || t.elsewhere {
		return 2, fail(1935, targetEn, targetDe) // cl_TEXT_TARGET_NOT_FOUND
	}
	// Chat: the other character's report (Create_Report and Link_Report).
	var other int
	err = s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font)
 VALUES(4,?,0,?,coalesce((SELECT db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=4),0)) RETURNING id_report`, s.game, s.date).Scan(&other)
	if err != nil {
		return 0, err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO trel_report_x_character VALUES(?,?)`, other, target.id); err != nil {
		return 0, err
	}
	var class, noCategory bool
	err = s.db.QueryRowContext(ctx, `SELECT count(*)>0,coalesce(max(fi_profession_category IS NULL),0) FROM tkey_character
 JOIN tfix_character_class ON fi_character_class=id_character_class WHERE id_character=?`, target.id).Scan(&class, &noCategory)
	if err != nil {
		return 0, err
	}
	if !class {
		s.record(ctx, true, "msim_character_actions_information: Chat_Keywords", "No result in query")
	} else if noCategory {
		// Assigning Null to l_profession_category raises an error, and
		// Chat_Err leaves with the initial gci_EXE_USER_ERROR (#109).
		s.record(ctx, true, "msim_character_actions_information: Chat", "Invalid use of Null")
		return 2, nil
	}
	err = s.chatSay(ctx, r.report, 2979, 3, []any{date, target.en, target.sex}, []any{datum, target.de, target.sex})
	if err != nil {
		return 0, err
	}
	// Add_GOB_Description_to_Report (mstd_description:1079) is not ported (#110).
	// Dislike_Level only reads, and only rumors, stories and keywords use it.
	if !t.understood {
		return 5, s.chatSay(ctx, r.report, 2675, 2, nil, nil)
	}
	greet := func(report, speaker int) error {
		var text int
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_greeting_text),0) FROM tkey_character WHERE id_character=?`, speaker).Scan(&text); err != nil {
			return err
		}
		if text > 0 {
			en, de := s.chatGetText(ctx, text)
			return s.chatSay(ctx, report, 2677, 2, []any{en}, []any{de})
		}
		return s.chatSay(ctx, report, 2885, 2, nil, nil)
	}
	if err := greet(r.report, target.id); err != nil {
		return 0, err
	}
	if err := s.chatSay(ctx, other, 2887, 2, []any{actor.en}, []any{actor.de}); err != nil {
		return 0, err
	}
	if err := greet(other, actor.id); err != nil {
		return 0, err
	}
	// Rumors and stories are empty here; Get_Characters_Deeds (mstd_deed:241)
	// has no ORDER BY, so deeds are taken by ID (#106).
	var deeds []int
	rows, err := s.db.QueryContext(ctx, `SELECT fi_deed FROM trel_character_rewarding_deed WHERE NOT db_momentarily_forgotten AND fi_character=? ORDER BY fi_deed`, target.id)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		deeds = append(deeds, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	status := 6
	if len(deeds) > 0 {
		status = 7
		if err := s.chatTell(ctx, r.report, other, actor, target, deeds, left); err != nil {
			return 0, err
		}
	} else {
		id := 2986 + int(s.random.Float64()*14) // cl_TEXT_CHATTING_ABOUT_NOTHING_SPECIAL1–14
		en, de := s.chatGetText(ctx, id)
		if err := s.chatAdd(ctx, r.report, en, de); err != nil {
			return 0, err
		}
		if err := s.chatAdd(ctx, other, en, de); err != nil {
			return 0, err
		}
	}
	if err := s.chatSay(ctx, r.report, 2889, 4, nil, nil); err != nil {
		return 0, err
	}
	return status, s.chatSay(ctx, other, 2889, 4, nil, nil)
}

// Chat_Tell_From_List (msim_character_actions_information:5075) for deeds
// and the target's own background.
func (s *simulation) chatTell(ctx context.Context, report, other int, actor, target chatPerson, deeds []int, left *float64) error {
	listener := supplyPerson{simulation: s, id: actor.id}
	// VBA And evaluates both operands: the luck roll is always taken.
	tellOwn := listener.luck(ctx, false) <= chatUnopposed(s.traitValue(ctx, target.id, 8), 6) && target.background > 0
	told, count := false, 0
	for *left > 0 && (len(deeds) > 0 || tellOwn && !told) {
		// The Rnd in the If is evaluated on every pass.
		roll := s.random.Float64()
		if tellOwn && (len(deeds) == 0 || !told && roll <= 1/(1+float64(len(deeds)))) {
			told = true
			en, de := s.chatGetText(ctx, target.background)
			*left -= chatTellingTime(en, de)
			if err := s.chatSay(ctx, report, 2783, 4, []any{en, target.sex}, []any{de, target.sex}); err != nil {
				return err
			}
			if err := s.chatSay(ctx, other, 2803, 2, nil, nil); err != nil {
				return err
			}
			continue
		}
		// Random_Index_From_GOL draws again when Rnd returns exactly zero.
		pick := s.random.Float64()
		if pick == 0 {
			pick = s.random.Float64()
		}
		i := int(float64(len(deeds)) * pick)
		count++
		var quest int
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_quest_text),0) FROM tkey_deed WHERE id_deed=?`, deeds[i]).Scan(&quest); err != nil {
			return err
		}
		en, de := s.chatGetText(ctx, quest)
		*left -= chatTellingTime(en, de)
		if err := s.chatSay(ctx, report, 2811, 4, []any{en, target.sex}, []any{de, target.sex}); err != nil {
			return err
		}
		// The intelligence check to learn only stores rumors and stories.
		listener.luck(ctx, false)
		deeds = append(deeds[:i], deeds[i+1:]...)
	}
	if count == 0 {
		return nil
	}
	return s.chatSay(ctx, other, 2809, 2, []any{count, chatNumber(count, false)}, []any{count, chatNumber(count, true)})
}

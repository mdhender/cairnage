// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

// Understand_Others_Level_GOL (mstd_game_object) for two characters, with
// Understand_Language_Level and Knowing_A_Related_Language (mstd_language:146)
// for speech. Ties keep the lowest language ID.
func (s *simulation) chatUnderstanding(ctx context.Context, actor, target chatPerson) (float64, error) {
	if actor.imprisoned || actor.hospitalized {
		return 0, nil // Check_For_Ableness removes the only listener
	}
	rows, err := s.db.QueryContext(ctx, `WITH known(c,l,f) AS (SELECT fi_character,fi_language,iif(db_fluent,1,.8) FROM trel_character_x_language WHERE NOT db_momentarily_forgotten),
 level(c,l,v) AS (SELECT k.c,k.l,k.f FROM known k
  UNION ALL SELECT k.c,t.fi_parent_language,k.f*t.dn_similarity_percentage FROM known k JOIN trel_language_tree t ON t.fi_language=k.l
  UNION ALL SELECT k.c,t.fi_language,k.f*t.dn_similarity_percentage FROM known k JOIN trel_language_tree t ON t.fi_parent_language=k.l
  UNION ALL SELECT k.c,u.fi_language,k.f*t.dn_similarity_percentage*u.dn_similarity_percentage FROM known k
   JOIN trel_language_tree t ON t.fi_language=k.l JOIN trel_language_tree u ON u.fi_parent_language=t.fi_parent_language),
 best(c,l,v) AS (SELECT c,l,iif(EXISTS(SELECT 1 FROM known WHERE known.c=level.c AND known.l=level.l),
  (SELECT f FROM known WHERE known.c=level.c AND known.l=level.l),max(v)) FROM level GROUP BY c,l)
 SELECT coalesce(a.v,0)*coalesce(b.v,0) FROM tkey_language
 LEFT JOIN best a ON a.c=?1 AND a.l=id_language LEFT JOIN best b ON b.c=?2 AND b.l=id_language
 WHERE id_language>0 ORDER BY id_language`, actor.id, target.id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	best := 0.
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			return 0, err
		}
		best = max(best, v)
	}
	return best, rows.Err()
}

"""Exercise the private Game 10 CLI workflow. Run from the repository root."""
import json
import os
import sqlite3
import subprocess
import tempfile
import time
from contextlib import closing
from pathlib import Path


def check(ok, message):
    if not ok:
        raise SystemExit(f'Withhold all reports: {message}')


def query(world, sql):
    with closing(sqlite3.connect(world.as_uri() + '?mode=ro', uri=True)) as db:
        return db.execute(sql).fetchall()


def simulate(out, source, days, inbox=None, fail=False):
    args = ['go', 'run', './cmd/simulate', '-game', '10', '-source', source,
            '-days', str(days), '-out', out]
    if inbox:
        args.extend(['-inbox', inbox])
    if fail:
        # Occupy the report path while the simulator is backing up the world.
        # Neither the database nor the saved inbox carries the fault into replay.
        with subprocess.Popen(args, stderr=subprocess.PIPE, text=True) as proc:
            cycle = out / 'cycle-1'
            while not cycle.exists() and proc.poll() is None:
                time.sleep(.01)
            (cycle / 'reports').mkdir()
            _, error = proc.communicate()
            check(proc.returncode and 'generate reports for day 232' in error, 'wrong failure')
        check(not (cycle / 'after.db').exists() and not any((cycle / 'reports').iterdir()),
              'failed day produced output')
        check(query(out / 'world.db', STATE) == [(232, 0, 0)], 'failed day not pending')
        return cycle
    subprocess.run(args, check=True)
    world = out / 'world.db'
    check(query(world, 'PRAGMA integrity_check') == [('ok',)] and
          not query(world, 'PRAGMA foreign_key_check'), f'{out.name} integrity')
    warnings = query(world, '''SELECT dl_module_day,ds_procedure,ds_entry_text
                               FROM tdta_simulation_log WHERE db_error ORDER BY dl_module_day''')
    # Direct visits hit the preserved location error once per attempt (#95).
    day = query(world, STATE)[0][0]
    expected = [(d, 'mstd_character_actions_check: Check_Same_Physical_Location', 'Type mismatch')
                for d in range(232, min(day, 234) + 1)]
    check(warnings == expected, f'{out.name}: unexpected warning history')
    return world


STATE = '''SELECT dl_current_module_date,db_current_module_date_updated,fi_simulation_status
           FROM tkey_Mystic_Realms_game WHERE id_game=10'''
PLAYERS = (21, 22)


def rehearse(root):
    players = json.loads(Path('cmd/seed/example.json').read_text())
    players[0]['Login'], players[1]['Login'] = 'PineLogin', 'DockLogin'
    players[0]['Account'], players[1]['Account'] = 7138256, 8467135
    players[0]['Characters'][0]['Name'] = 'PineHero'
    players[1]['Characters'][0]['Name'] = 'DockHero'
    players[1]['Characters'][0]['Items']['150'] = 1
    players[0]['Characters'].append(dict(ID=100003, Name='Relay', Class=12,
                                         Items={'2': 20, '190': 1}))
    config = root / 'positions.json'
    config.write_text(json.dumps(players))
    seed = root / 'seed'
    subprocess.run(['go', 'run', './cmd/seed', '-source', 'games/perditia/start.db',
                    '-positions', config, '-out', seed], check=True)
    source = seed / 'world.db'
    templates = {p: (seed / f'position-{p}.txt').read_text() for p in PLAYERS}
    secrets = [p['Login'] for p in players] + [str(p['Account']) for p in players]
    with closing(sqlite3.connect(source)) as db, db:
        db.execute('PRAGMA foreign_keys=ON')
        secrets.extend(row[0] for row in db.execute('SELECT ds_Kodewort FROM tkey_Spielteilnehmer'))
        # Stage old compiler output (#76) and an addressed event before changing
        # control (#69). Only this disposable fixture gets direct writes.
        db.execute('UPDATE tkey_Mystic_Realms_position SET db_alternative_language=1 WHERE id_position=22')
        for p, marker in zip(PLAYERS, ('PinePast', 'DockPast')):
            line = marker + '\n' + templates[p].splitlines()[0]
            db.execute('''INSERT INTO tdta_report(fi_game,fi_report_type,dl_module_day,fi_player_position,dm_text,dm_text_german)
                          VALUES(10,2,225,?,?,?)''', (p, line, line.replace('begin_Mys', 'beginne_Mys')))
        event = db.execute('''INSERT INTO tdta_report(fi_game,fi_report_type,dl_module_day,fi_player_position,dm_text)
                              VALUES(10,4,225,21,'PineEvent')''').lastrowid
        db.execute('INSERT INTO trel_report_x_character VALUES(?,100003)', (event,))
        changed = db.execute('''UPDATE tkey_character SET fi_controlling_character=100002
                                WHERE id_character=100003 AND cf_ordering_game_position=21''')
        check(changed.rowcount == 1, 'missing original controller')

    def moves(name, orders):
        path = root / name
        path.mkdir()
        for p, body in orders.items():
            text = templates[p].replace('\n\n', f'\n{body}\n')
            if p == 22:
                text = text.replace('begin_Mys', 'beginne_Mys').replace('end_Mys', 'beende_Mys')
            (path / f'{p}.txt').write_text(text)
        return path

    # Finish the recovery drill even if the report gate fails. No file leaves
    # the temporary directory. Never print a private marker or report body.
    disclosures = []

    def reports(world, day, charges):
        check(query(world, STATE) == [(day, 1, 0)], f'day {day} incomplete')
        files = sorted(world.parent.glob('cycle-*/reports/*'))
        check([f.name for f in files] == [f'position-{p}.txt' for p in PLAYERS], 'unexpected recipients')
        trail, town = (f.read_text() for f in files)
        for p, text, other, header, markers in [
            (21, trail, town, 'begin_Mys', ['PineHero', 'c#100001 item #145 ']),
            (22, town, trail, 'beginne_Mys', ['DockHero', 'c#100002 item #150 ', 'c#100003 item #190 ']),
        ]:
            check(text.startswith(f'Game 10 | Position #{p} | Turn {(day-226)//5+1} | Day {day}\n'), 'wrong header')
            check(not any(s.casefold() in text.casefold() for s in secrets), 'account disclosure')
            check(text.count(header + '(****)') == int(day == 226 or p in charges), 'masked compiler header')
            if day == 226:
                markers += ['PinePast', 'PineEvent'] if p == 21 else ['DockPast']
            if day == 231:
                markers.append('(c#100001,0.317) OK' if p == 21 else '(c#100002,0.419) OK')
            if p in charges:
                label = 'Syntax errors: 0; move size:' if p == 21 else 'Syntaxfehler: 0; Zuggröße:'
                check(f'{label} {charges[p]:.2f}' in text, f'day {day}: compiler charges')
            for marker in markers:
                check(marker in text, f'day {day}: missing marker for position {p}')
                if marker.removesuffix(' OK').casefold() in other.casefold():
                    kind = 'character name' if marker.endswith('Hero') else 'private marker'
                    disclosures.append(f'day {day}: position {p} {kind} in the other report')
        return trail, town

    initial = simulate(root / 'initial', source, 1)
    trail, town = reports(initial, 226, {})
    check('map 10 (20,10)' in trail and 'habitation #90004' in town, 'starting locations')
    first = simulate(root / 'first', initial, 5, moves('inbox1', {
        21: 'rest(c#100001,0.317)\nmove(1,c#100001,"3")',
        22: 'ruhe(c#100002,0.419)\nodd_jobs(1,c#100002)\nbuy(2,c#100002,1,"#3")'}))
    trail, town = reports(first, 231, {21: 2, 22: 3})
    check('walked to (21,10)' in trail and 'c#100002 item #3 ' in town, 'first turn results')
    # The wrong-owner probe deliberately borrows the other report's ID.
    inbox = moves('inbox2', {21: 'rest(c#100002)\nif HAST("c#100001") > 2 then rest(1,c#100001)',
                             22: 'visit_building(c#100002,b#90027)'})
    control = simulate(root / 'control', first, 1, inbox)
    failed = simulate(root / 'failed', first, 5, inbox, fail=True)
    replay = simulate(root / 'replay', failed / 'before.db', 1, failed / 'moves')
    for sql in [
        STATE,
        'SELECT dl_game_date,dl_moves_sent_out FROM tdta_Mystic_Realms_game_move_log ORDER BY 1',
        'SELECT * FROM tkey_character ORDER BY id_character',
        'SELECT * FROM trel_character_x_item ORDER BY fi_character,fi_item',
        'SELECT * FROM trel_character_x_skill ORDER BY fi_character,fi_skill',
        'SELECT * FROM trel_market_x_item ORDER BY fi_market,fi_item',
        'SELECT * FROM tkey_Mystic_Realms_position ORDER BY id_position',
        '''SELECT id_order_to_be_executed,fi_position,fi_order,dl_module_day,ds_order_line,ds_condition_line,
                  fi_order_execution_status,dd_line_cost,dl_retries_left,dl_repeats_left,fi_execution_report
           FROM tdta_order_to_be_executed ORDER BY 1''',
        '''SELECT id_report,fi_player_position,dm_text,dm_text_german FROM tdta_report WHERE dl_module_day=232 ORDER BY 1''',
    ]:
        check(query(control, sql) == query(replay, sql), 'replay mismatch: ' + sql)
    for path in (control, replay):
        check(not list(path.parent.glob('cycle-*/reports/*')), 'premature report')
    resumed = simulate(root / 'resume', replay, 4)
    trail, town = reports(resumed, 236, {21: 3, 22: 1})
    check(trail.count('Order refused: you do not control this executor.') == 3 and 'rest(c#100002)' not in town
          and 'does not belong to your position' not in trail and 'Order refused' not in town and 'nicht über' not in town
          and 'has_time_left' in trail and 'has_time_left' not in town,
          'wrong-owner feedback')
    check('b#90027' in town and 'b#90027' not in trail and town.count('dieses Gebäude besuchen') == 3,
          'visit feedback')
    check(query(resumed, '''SELECT id_position,dl_number_of_moves_sent_in,dd_last_move_size,dl_last_move_syntax_errors
                           FROM tkey_Mystic_Realms_position ORDER BY 1''') == [(21,2,3,0),(22,2,1,0)], 'move charges')
    check(query(resumed, '''SELECT fi_position,fi_order,fi_order_execution_status,dd_line_cost,dl_retries_left
                          FROM tdta_order_to_be_executed WHERE dl_module_day>=232 ORDER BY 1,dl_module_day''') ==
          [(21,'REST',2,1,0),(21,'REST',0,2,3),(22,'VBUI',2,1,0)], 'queue after recovery')
    # Both next actions use only previously reported locations and character IDs.
    check('map 10 (21,10)' in trail and 'habitation #90004' in town, 'next move locations')
    missing = simulate(root / 'missing', resumed, 5, moves('inbox3', {21: 'move_to(c#100001,"20/10")'}))
    trail, town = reports(missing, 241, {21: 1})
    check('walked to (20,10)' in trail and 'Zuggröße:' not in town, 'missing move feedback')
    check(query(missing, '''SELECT id_position,dl_number_of_moves_sent_in FROM tkey_Mystic_Realms_position ORDER BY 1''') ==
          [(21,3),(22,2)], 'missing move counted')
    check(query(missing, '''SELECT fi_order,fi_order_execution_status,dl_retries_left FROM tdta_order_to_be_executed
                           WHERE ds_condition_line IS NOT NULL OR fi_order='MOVT' ORDER BY id_order_to_be_executed''') ==
          [('REST',0,3),('MOVT',7,3)], 'condition across report date or follow-up order')
    follow = simulate(root / 'follow', missing, 1, moves('inbox4', {22: 'odd_jobs(c#100002)'}))
    # Odd_Jobs can end in a luck-based refusal (msim_character_actions:1142).
    # Other failures also use status 5, so check the order's own feedback.
    outcome = query(follow, '''SELECT o.fi_position,o.fi_order,o.fi_executing_game_object_type,
                              o.dl_executing_game_object_id,o.dd_line_cost,o.fi_order_execution_status,
                              r.dm_text LIKE '% earned % from odd jobs in % days.',
                              r.dm_text LIKE '% refused menial work.'
                              FROM tdta_order_to_be_executed o LEFT JOIN tdta_report r ON r.id_report=o.fi_execution_report
                              WHERE o.dl_module_day=242''')
    check(outcome in ([(22,'ODDJ',6,100002,1,7,1,0)], [(22,'ODDJ',6,100002,1,5,0,1)]),
          f'town follow-up: {outcome}')
    print('Checked days 226/231/236/241, day 232 replay, charges, retries and both follow-ups.', flush=True)
    check(not disclosures, '; '.join(disclosures))


if __name__ == '__main__':
    os.umask(0o077)
    with tempfile.TemporaryDirectory() as directory:
        rehearse(Path(directory))

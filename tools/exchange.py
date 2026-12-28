"""Game 10 only: run against a disposable, single-GM local PBeM Exchange.

Use PBEM_LOCAL_TOKEN (game-scoped), --port and --db for the same instance.
Use slug perditia, numeric day labels starting at 226, and synthetic holders
player21@example.com and player22@example.com. Lock before pulling. Pass a
new inbox to pull, then the reviewed cycle reports directory to stage and
separately to publish. Never change assignments or stage concurrently.
"""
import argparse
import hashlib
import http.client
import io
import json
import os
import re
import sqlite3
import tempfile
import zipfile
from contextlib import closing
from datetime import datetime, timezone
from pathlib import Path


PLAYERS = ('21', '22')
LIMIT = 16 << 20


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def request(args, suffix, body=None):
    # No proxies, redirects, arbitrary URLs or fallback to a live token.
    headers = {'Authorization': 'Bearer ' + os.environ['PBEM_LOCAL_TOKEN']}
    if body is not None:
        headers['Content-Type'] = 'application/zip' if body else 'application/json'
    with closing(http.client.HTTPConnection('127.0.0.1', args.port, timeout=30)) as conn:
        conn.request('GET' if body is None else 'POST',
                     f'/api/v1/games/perditia/turns/{args.turn}{suffix}', body, headers)
        response = conn.getresponse()
        require(response.status == 200, f'Exchange {suffix}: HTTP {response.status}')
        length = response.length
        data = response.read(LIMIT + 1)
        require(len(data) <= LIMIT and length in (None, len(data)), 'Incomplete or oversized transfer')
        return data if suffix == '/orders.zip' else json.loads(data)


def check_turn(db, args):
    row = db.execute('''SELECT g.id,t.sequence,t.label,t.state,t.opened_at,t.locked_at,t.deadline_at
                        FROM turns t JOIN games g ON g.id=t.game_id
                        WHERE g.slug='perditia' AND g.status='active' AND t.id=?''', (args.turn,)).fetchone()
    require(row and row[1:3] == (args.sequence, str(args.day)) and row[3] in ('locked', 'published'),
            'Wrong game, day or turn state')
    digest = hashlib.sha256(os.environ['PBEM_LOCAL_TOKEN'].encode()).hexdigest()
    require(db.execute('''SELECT 1 FROM api_tokens WHERE token_hash=? AND game_id=?
                          AND revoked_at IS NULL''', (digest, row[0])).fetchone(),
            'Expected a token scoped to this local game')
    holders = db.execute('''SELECT p.identifier,a.email FROM positions p
        JOIN position_assignments pa ON pa.position_id=p.id AND pa.ended_at IS NULL
        JOIN memberships m ON m.id=pa.membership_id AND m.status='active' AND m.role='player'
        JOIN accounts a ON a.id=m.account_id AND a.status='active'
        WHERE p.game_id=? AND p.status='active' AND pa.assigned_at<=? ORDER BY p.identifier''',
                         (row[0], row[4])).fetchall()
    require(holders == [(p, f'player{p}@example.com') for p in PLAYERS], 'Unexpected position holders')
    detail = request(args, '')
    turn = detail['turn']
    require((turn['id'], turn['game_id'], turn['sequence'], turn['label'], turn['state']) ==
            (args.turn, *row[:4]) and detail['summary']['expected_positions'] == 2,
            'Exchange and local database disagree')
    return row


def pull(db, args):
    turn = check_turn(db, args)
    require(turn[3] == 'locked', 'Pull requires a locked turn')
    raw = request(args, '/orders.zip')
    rows = db.execute('''SELECT p.identifier,f.original_name,f.sha256,f.created_at,a.email
        FROM files f JOIN positions p ON p.id=f.position_id JOIN accounts a ON a.id=f.uploaded_by
        WHERE f.turn_id=? AND f.category='order' AND f.present_at_lock=1 ORDER BY p.identifier''',
                      (args.turn,)).fetchall()
    orders = read_orders(raw, 'perditia', args.sequence, args.day, *turn[4:])
    require(sorted((*o[:4], f'player{o[0]}@example.com') for o in orders) == rows and check_turn(db, args) == turn,
            'Sender or locked submission mismatch')
    write_inbox(args.directory, orders)


def read_orders(raw, slug, sequence, day, opened, locked, deadline):
    prefix = f'{slug}-turn-{sequence:03d}/'
    names = [prefix + 'manifest.json']
    orders = []
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        require(sum(f.file_size for f in archive.infolist()) <= LIMIT, 'Oversized export')
        manifest = json.loads(archive.read(names[0]))
        require((manifest['game'], manifest['turn_sequence'], manifest['turn_label'], manifest['turn_state'])
                == (slug, sequence, str(day), 'locked'), 'Wrong export')
        require(sorted(entry['position'] for entry in manifest['positions']) == list(PLAYERS), 'Wrong roster')
        for entry in manifest['positions']:
            p, files = entry['position'], entry['files']
            require(len(files) <= 1 and entry['submitted'] is bool(files), 'Ambiguous submission')
            if not files:
                names.append(f'{prefix}orders/{p}/')
                continue
            f = files[0]
            require(sequence > 1 and f['filename'].lower() == 'orders.txt' and
                    f['path'] == f"orders/{p}/{f['filename']}", 'Unexpected order file')
            names.append(prefix + f['path'])
            data = archive.read(names[-1])
            digest = hashlib.sha256(data).hexdigest()
            require(len(data) == f['size_bytes'] and digest == f['sha256'], 'Damaged order')
            stamp = int(datetime.strptime(f['uploaded_at'], '%Y-%m-%dT%H:%M:%SZ').replace(tzinfo=timezone.utc).timestamp())
            require(opened <= stamp <= locked and (deadline is None or stamp <= deadline), 'Stale or late order')
            require(re.match(rb'(?i)begin(?:ne)?_Mys\(10,' + p.encode() + rb',', data), 'Wrong move header')
            orders.append((p, f['filename'], digest, stamp, data))
        require(sorted(names) == sorted(archive.namelist()), 'Unexpected or duplicate ZIP entry')
    return orders


def write_inbox(inbox, orders):
    require(not inbox.exists() and not inbox.is_symlink(), 'Use a fresh inbox')
    with tempfile.TemporaryDirectory(dir=inbox.parent, prefix='.cairnage-') as tmp:
        for p, _, _, stamp, data in orders:
            path = Path(tmp) / f'position-{p}.txt'
            path.write_bytes(data)
            os.utime(path, (stamp, stamp))
        Path(tmp).rename(inbox)
    print(f'{len(orders)} submitted, {2-len(orders)} missing')


def report_archive(directory, sequence, day):
    expected = []
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, 'w') as archive:
        for p in PLAYERS:
            path = directory / f'position-{p}.txt'
            require(path.is_file() and not path.is_symlink(), 'Missing or linked report')
            data = path.read_bytes()
            header = f'Game 10 | Position #{p} | Turn {sequence} | Day {day}\n'
            require(data.startswith(header.encode()), 'Wrong report recipient or day')
            # Text 68 names the foreign executor (#175). Keep the original GM
            # report intact and withhold the entire batch in either language.
            text = ' '.join(data.decode().casefold().split())
            require('does not belong to your position' not in text and 'da ihr nicht über' not in text,
                    'Withhold reports: wrong-owner disclosure (#175)')
            require(not re.search(r'begin(?:ne)?_mys\s*\((?!\*{4}\))', text), 'Unmasked move header')
            archive.writestr(f'reports/{p}/{path.name}', data)
            expected.append((p, path.name, hashlib.sha256(data).hexdigest(), 'private_report'))
    return buf.getvalue(), expected


def stage_reports(post, archive):
    preview = post('/reports/import?dry_run=1', archive)
    require(preview['dry_run'] and preview['matched_positions'] == preview['active_positions'] == 2 and
            preview['private_files'] == 2 and not preview['shared_files'], 'Unexpected preview')
    result = post('/reports/import', archive)
    require(result['staged'] and result['recipients'] == result['private_files'] == 2 and
            not result['shared_files'], 'Unexpected staging result')


def reports(db, args):
    turn = check_turn(db, args)
    archive, expected = report_archive(args.directory, args.sequence, args.day)

    def inventory():
        return db.execute('''SELECT p.identifier,f.original_name,f.sha256,f.category,f.published_at IS NOT NULL
            FROM files f LEFT JOIN positions p ON p.id=f.position_id
            WHERE f.turn_id=? AND f.category IN ('private_report','shared_report') AND f.deleted_at IS NULL
            ORDER BY p.identifier''', (args.turn,)).fetchall()

    if args.action == 'stage' and turn[3] == 'locked' and not inventory():
        stage_reports(lambda suffix, data: request(args, suffix, data), archive)
    require(check_turn(db, args) == turn and inventory() == [(*r, turn[3] == 'published') for r in expected],
            'Turn or report inventory mismatch; withhold publication')
    if turn[3] == 'published':
        print('Already published')
    elif args.action == 'stage':
        print('Two private reports staged; unpublished')
    else:
        result = request(args, '/publish', b'')
        require(result['published_reports'] == 2 and not result['next_turn_opened'] and
                check_turn(db, args)[3] == 'published' and inventory() == [(*r, True) for r in expected],
                'Check publication state before retrying')
        print('Two private reports published locally')


if __name__ == '__main__':
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=('pull', 'stage', 'publish'))
    parser.add_argument('directory', type=Path)
    parser.add_argument('--db', required=True, type=Path)
    parser.add_argument('--port', required=True, type=int)
    parser.add_argument('--turn', required=True, type=int, help='Exchange turn ID')
    parser.add_argument('--day', required=True, type=int, help='Game 10 report day')
    args = parser.parse_args()
    require(args.day >= 226 and (args.day-226) % 5 == 0, 'Invalid report day')
    args.sequence = 1 + (args.day-226)//5
    require(os.getenv('PBEM_LOCAL_TOKEN'), 'Set PBEM_LOCAL_TOKEN for this disposable instance')
    with closing(sqlite3.connect(args.db.resolve().as_uri() + '?mode=ro', uri=True)) as db:
        if args.action == 'pull':
            pull(db, args)
        else:
            reports(db, args)

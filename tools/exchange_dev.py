"""Synthetic Game 10 rehearsal only. Run from the repository root, one GM at a time.

Use status, open, submit (after day 226), lock, pull, stage, publish, verify
in order. Under games/perditia/batch5, seed into seed/, place position-N.txt
in orders-DAY/, then simulate from orders-DAY/inbox into DAY/. Review reports
before staging. Start on day 226, then every fifth day. Never change holders.
"""
import argparse
import hashlib
import html
import json
import os
import re
import secrets
import stat
from contextlib import closing, contextmanager
from datetime import datetime
from http.client import HTTPSConnection
from http.cookies import SimpleCookie
from pathlib import Path
from urllib.parse import urlencode

from exchange import LIMIT, PLAYERS, read_orders, report_archive, require, stage_reports, write_inbox


HOST = 'pbem.pbbgaming.com'
ROOT = Path('games/perditia/batch5')
EMAIL = {'GM': 'gm01@example.com', '21': 'acct01@example.com', '22': 'acct02@example.com'}


def credentials():
    path = Path('.env.agents.local')
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid() and
            stat.S_IMODE(info.st_mode) == 0o600, 'Expected private 0600 credential file')
    cfg = {}
    for line in path.read_text().splitlines():
        if line.startswith('PBEM_DEV_'):
            key, sep, value = line[9:].partition('=')
            require(sep and key not in cfg, 'Ambiguous credential setting')
            value = value.strip()
            if len(value) >= 2 and value[0] in "'\"" and value[0] == value[-1]:
                value = value[1:-1]
            cfg[key] = value
    require(cfg['URL'] == 'https://' + HOST and cfg['GAME'] == 'cd', 'Unexpected development target')
    for p, key in [('GM', 'GM'), ('21', 'PLAYER_01'), ('22', 'PLAYER_02')]:
        require(cfg[key + '_EMAIL'] == EMAIL[p] and cfg[key + '_PASSWORD'], 'Wrong development account')
    return cfg


def send(path, data=None, *, jar=None, mime='application/json', status=200):
    headers = {'Origin': 'https://' + HOST, 'Content-Type': mime}
    if jar is None:
        require(path == '/api/v1/whoami' or path.startswith('/api/v1/games/cd/turns'), 'Unexpected API path')
        headers['Authorization'] = 'Bearer ' + cfg['GM_TOKEN']
    elif jar:
        headers['Cookie'] = '; '.join(m.OutputString(attrs=[]) for m in jar.values())
    with closing(HTTPSConnection(HOST, timeout=30)) as conn:
        conn.request('GET' if data is None else 'POST', path, data, headers)
        response = conn.getresponse()
        require(response.status == status, f'{path}: HTTP {response.status}')
        if jar is not None:
            for key, value in response.getheaders():
                if key.lower() == 'set-cookie':
                    jar.load(value)
        length = response.length
        raw = response.read(LIMIT + 1)
        require(len(raw) <= LIMIT and length in (None, len(raw)), 'Incomplete or oversized response')
        if status == 303:
            return response.getheader('Location')  # Never follow redirects with credentials.
        if path.endswith(('/download', '.zip')):
            return raw
        return json.loads(raw) if jar is None else raw.decode()


@contextmanager
def session(p):
    jar = SimpleCookie()
    password = cfg[{'GM': 'GM_PASSWORD', '21': 'PLAYER_01_PASSWORD', '22': 'PLAYER_02_PASSWORD'}[p]]
    form = urlencode({'email': EMAIL[p], 'password': password, 'next': '/dashboard'})
    try:
        send('/login', form, jar=jar, mime='application/x-www-form-urlencoded', status=303)
        profile = send('/account', jar=jar)
        require(f'id="email" type="email" value="{EMAIL[p]}"' in profile, 'Session identity mismatch')
        yield jar
    finally:
        if jar:
            send('/logout', b'', jar=jar, status=303)


def rows(page):
    for row in re.findall(r'<tr>(.*?)</tr>', page, re.S):
        cells = [html.unescape(re.sub('<[^>]*>', '', cell)).strip()
                 for cell in re.findall(r'<td>(.*?)</td>', row, re.S)]
        if cells:
            yield row, cells


def roster(gm):
    holders = {}
    for row, cells in rows(send('/gm/2/players', jar=gm)):
        link = re.search(r'href="/gm/2/positions/(\d+)"', row)
        if link:
            p = cells[0]
            require(p in PLAYERS and p not in holders and cells[3] == 'Active' and
                    cells[2].endswith(f'({EMAIL[p]})'), 'Unexpected position assignment')
            holders[p] = link[1]
    require(set(holders) == set(PLAYERS), 'Incomplete roster')
    return holders


def submit(p, position, turn):
    data = (root / f'position-{p}.txt').read_bytes()
    template = (ROOT / 'seed' / f'position-{p}.txt').read_bytes()
    require(data.splitlines()[0] == template.splitlines()[0] and data.startswith(f'begin_Mys(10,{p},'.encode()),
            'Use the synthetic move template for this position')
    digest = hashlib.sha256(data).hexdigest()
    receipt = root / f'receipt-{p}.json'
    with session(p) as player:
        page = send('/games/2', jar=player)
        require(f'name="turn_id" value="{turn}"' in page and f'name="position_id" value="{position}"' in page,
                'Wrong player or open turn')
        if not receipt.exists():
            require('/games/2/orders/' not in page, 'Existing order without local receipt; inspect before retry')
            boundary = secrets.token_hex(16)
            parts = [f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'
                     for key, value in [('position_id', position), ('turn_id', turn)]]
            parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="files"; filename="orders.txt"\r\nContent-Type: text/plain\r\n\r\n')
            body = ''.join(parts).encode() + data + f'\r\n--{boundary}--\r\n'.encode()
            location = send('/games/2/orders', body, jar=player, mime='multipart/form-data; boundary=' + boundary, status=303)
            require(location == '/games/2?notice=orders-uploaded', 'Unexpected upload acknowledgment')
            page = send('/games/2', jar=player)
        ids = re.findall(r'href="/games/2/orders/(\d+)/download"', page)
        require(len(ids) == 1 and send(f'/games/2/orders/{ids[0]}/download', jar=player) == data,
                'Uploaded bytes differ')
        record = [turn, position, p, ids[0], digest]
        if receipt.exists():
            require(json.loads(receipt.read_text()) == record, 'Submission changed')
        else:
            with receipt.open('x') as out:
                json.dump(record, out)


def pull(gm, holders, turn):
    tid = turn['id']
    raw = send(f'/api/v1/games/cd/turns/{tid}/orders.zip')
    times = [datetime.fromisoformat(turn[k]).timestamp() if turn.get(k) else None
             for k in ('opened_at', 'locked_at', 'deadline_at')]
    orders = read_orders(raw, 'cd', sequence, day, *times)
    for p, name, digest, _, data in orders:
        page = send(f'/gm/2/turns/{tid}/positions/{holders[p]}', jar=gm)
        current = [(row, cells) for row, cells in rows(page) if len(cells) == 7 and cells[5] == 'Present at lock']
        require(len(current) == 1, 'Missing locked submission')
        row, cells = current[0]
        file_id = re.search(r'href="/gm/2/files/(\d+)/download"', row)
        receipt = json.loads((root / f'receipt-{p}.json').read_text())
        require(file_id and receipt == [tid, holders[p], p, file_id[1], digest] and cells[0] == name and
                f'title="{digest}"' in row and data == (root / f'position-{p}.txt').read_bytes(),
                'Locked order does not match authenticated submission')
    require({p for p in PLAYERS if (root / f'receipt-{p}.json').exists()} == {o[0] for o in orders},
            'Missing previously submitted order')
    require(roster(gm) == holders and api()['turn'] == turn, 'Turn or roster changed')
    write_inbox(root / 'inbox', orders)


def inventory(gm, expected, published):
    detail = api()
    summary = detail['summary']
    require(detail['turn']['state'] == ('published' if published else 'locked') and
            (summary['staged_private'], summary['staged_shared'], summary['published_files']) ==
            ((0, 0, 2) if published else (2, 0, 0)), 'Unexpected report counts')
    page = send(f'/gm/2/turns/{tid}' + ('' if published else '/staged'), jar=gm)
    ids = {}
    for row, cells in rows(page):
        file_id = re.search(r'href="/gm/2/files/(\d+)/download"', row)
        if file_id:
            p = cells[0].partition(' — ')[0]
            require(p not in ids and any(p == pos and cells[1] == name and f'title="{digest}"' in row
                                         for pos, name, digest, _ in expected), 'Unexpected report or recipient')
            ids[p] = file_id[1]
    require(set(ids) == set(PLAYERS) and len(set(ids.values())) == 2, 'Missing private report')
    return ids


def api(suffix='', data=None):
    return send(f'/api/v1/games/cd/turns/{tid}{suffix}', data,
                mime='application/zip' if suffix.startswith('/reports/import') else 'application/json')


def run(gm, action):
    global tid
    holders = roster(gm)
    listing = send('/api/v1/games/cd/turns')
    game = listing['game']
    require((game['id'], game['slug'], game['name']) == (2, 'cd', 'cairnage-dev'), 'Unexpected game')
    turns = sorted(listing['turns'], key=lambda t: t['sequence'])
    if action == 'status':
        print('Verified cd roster; turns:', [(t['id'], t['sequence'], t['state']) for t in turns])
        return
    if action == 'open' and len(turns) == sequence - 1:
        require(all(t['state'] == 'published' and t['label'] == str(226 + 5*i) for i,t in enumerate(turns)),
                'Unexpected prior turns')
        turns.append(send('/api/v1/games/cd/turns', json.dumps({'label': str(day)}), status=201)['turn'])
    require(len(turns) >= sequence, 'Missing turn')
    turn = turns[sequence-1]
    tid = turn['id']
    require((turn['game_id'], turn['sequence'], turn['label']) == (2, sequence, str(day)), 'Unexpected turn')
    detail = api()
    require(detail['turn'] == turn and sorted(s['position'] for s in detail['submissions']) == list(PLAYERS),
            'Turn or submissions changed')
    state = turn['state']
    print(f'cd turn {tid}, day {day}: {state}')
    if action == 'open':
        require(state == 'draft' and api('/open', b'')['turn']['state'] == 'open', 'Expected draft')
    elif action == 'submit':
        require(state == 'open' and day > 226, 'Expected open order turn')
        for p in PLAYERS:
            submit(p, holders[p], tid)
    elif action == 'lock':
        require(state == 'open' and all(s['file_count'] == int((root / f"receipt-{s['position']}.json").exists())
                                      for s in detail['submissions']), 'Check submissions before lock')
        require(api('/lock', b'')['turn']['state'] == 'locked', 'Lock failed')
    elif action == 'pull':
        require(state == 'locked', 'Expected locked turn')
        pull(gm, holders, turn)
    else:
        directory = ROOT / str(day) / ('cycle-1' if day == 226 else 'cycle-5') / 'reports'
        archive, expected = report_archive(directory, sequence, day)
        if action == 'stage' and state == 'locked' and not detail['summary']['staged_private']:
            require(not detail['summary']['staged_shared'] and not detail['summary']['published_files'], 'Unexpected files')
            stage_reports(api, archive)
        ids = inventory(gm, expected, state == 'published')
        if action == 'publish' and state == 'locked':
            require(roster(gm) == holders, 'Roster changed')
            result = api('/publish', b'')
            require(result['published_reports'] == 2 and not result['next_turn_opened'] and
                    inventory(gm, expected, True) == ids, 'Inspect publication before retry')
        if action == 'verify':
            require(state == 'published', 'Not published')
            for p in PLAYERS:
                with session(p) as player:
                    for owner, file_id in ids.items():
                        body = send(f'/games/2/reports/{file_id}/download', jar=player, status=200 if owner == p else 403)
                        if owner == p:
                            require(body == (directory / f'position-{p}.txt').read_bytes(), 'Report bytes differ')
            print('Both private downloads match; both cross-player downloads denied')
    print(action, 'verified')


if __name__ == '__main__':
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=('status', 'open', 'submit', 'lock', 'pull', 'stage', 'publish', 'verify'))
    parser.add_argument('day', type=int)
    args = parser.parse_args()
    day = args.day
    require(day >= 226 and (day-226) % 5 == 0, 'Invalid day')
    sequence = 1 + (day-226)//5
    root = ROOT / f'orders-{day}'
    cfg = credentials()
    me = send('/api/v1/whoami')
    require(me['account']['email'] == EMAIL['GM'] and me['token'].get('game_slug', 'cd') == 'cd', 'Wrong GM')
    with session('GM') as gm:
        run(gm, args.action)

"""Generate schema.sql from the offline, schema-only GAE inventory. No MDBs or player rows."""
import csv
import re
import sqlite3
import sys
from collections import defaultdict
from fractions import Fraction
from pathlib import Path


def rows(name):
    with (Path(sys.argv[1]) / (name + '.tsv')).open(encoding='utf-8', newline='') as f:
        yield from csv.DictReader(f, delimiter='\t')


world = 'NM_orig-2008'
native = {'Myr_NM1': world, 'Myr_Mail': 'Mail-2008'}
tables = {r['table']: r for r in rows('coverage') if r['comparison'] != 'NM1-2005'}
fields = defaultdict(list)
keys = {}
indexes = defaultdict(list)
constraints = defaultdict(list)
triggers = defaultdict(list)


def index(table, columns, primary, unique):
    if primary:
        keys[table] = columns
    else:
        indexes[table].append((columns, unique))


def source(r):
    return tables.get(r['table'], {}).get('source')


def jet(r):
    return (r['snapshot'] == tables.get(r['table'], {}).get('baseline')
            and source(r) not in native and source(r) not in ('Myr_Website', 'Myr_Setup'))


for r in rows('jet-indexes'):
    if jet(r):
        cols = r['ordered_columns'].replace(':asc', '').replace(':desc', ' DESC')
        index(r['table'], cols, r['primary'] == '1', r['unique'] == '1')
for r in rows('sql-indexes'):
    if r['snapshot'] == native.get(source(r)):
        index(r['table'], r['ordered_columns'], r['primary'] == '1', r['unique'] == '1')


def mysql(r):
    # VBA also opens Myr_Setup directly. Its USD rate is separate from SeaJay's.
    if r['snapshot'] == 'Setup-2008':
        return 'setup_tdta_USD_rate' if r['table'] == 'tdta_USD_rate' else r['table']
    if r['snapshot'] == 'Website-2020' and r['table'] == 'tdta_move_news':
        return r['table']


for r in rows('mysql-keys'):
    if t := mysql(r):
        d = r['definition']
        cols = d.split('(')[1].rstrip(')').replace('`', '')
        index(t, cols, d.startswith('PRIMARY'), d.startswith('UNIQUE'))

ranges = {'int': (-2147483648, 2147483647), 'smallint': (-32768, 32767),
          'bit': (0, 1), 'byte': (0, 255), 'tinyint': (-128, 127)}


def field(t, name, kind, required, auto, default, width=0, checks=None):
    checks = list(checks or [])
    if kind in ranges:
        # INT (unlike INTEGER) never silently assigns a missing natural key.
        typ = 'INT'
        low, high = ranges[kind]
        checks.append(f'{name} BETWEEN {low} AND {high}')
    elif kind in ('char', 'varchar', 'nvarchar', 'text', 'ntext', 'mediumtext', 'longtext'):
        typ = 'TEXT COLLATE NOCASE'
        if width:
            checks.append(f'length({name}) <= {width}')
    elif kind in ('datetime', 'timestamp'):
        typ = 'TEXT'
        date = f'{name} IS NULL OR datetime({name}) IS NOT NULL'
        if default == "'0000-00-00 00:00:00'":
            date += f' OR {name} = {default}'
        checks.append(date)
    elif kind == 'decimal':
        # Jet Currency and the corresponding setup DECIMAL(20,4) use the same units.
        typ = 'INT'
        if default not in ('-', 'NULL'):
            scaled = Fraction(default) * 10000
            assert scaled.denominator == 1
            default = str(scaled)
    elif kind in ('float', 'real', 'double'):
        typ = 'REAL'
    elif kind in ('image', 'longblob'):
        typ = 'BLOB'
    else:
        raise ValueError((t, name, kind))
    if auto:
        typ = 'INTEGER PRIMARY KEY AUTOINCREMENT'
        if keys.get(t) == name:
            del keys[t]
        elif t in keys:
            constraints[t].append(f'UNIQUE ({keys.pop(t)})')
    elif required:
        typ += ' NOT NULL'
    if default not in ('-', 'NULL', '[withheld]'):
        typ += ' DEFAULT ' + default
    for check in checks:
        typ += f' CHECK ({check})'
    fields[t].append(f'{name} {typ}')


defaults = {}
for r in rows('sql-constraints'):
    t, expr = r['table'], r['expression']
    if r['snapshot'] != native.get(source(r)):
        continue
    if r['kind'] == 'D':
        defaults[r['object']] = expr.replace('(getdate())', 'CURRENT_TIMESTAMP')
    if r['kind'] == 'C':
        expr = expr.replace('convert(smallint,', 'CAST(').replace(' * 100)) /', ' * 100) AS INT) /')
        # The May backup already violates these checks. Keep the original
        # predicates on new writes without rewriting historical game state.
        if r['object'] in ('CK tkey_group fi_leading_character', 'CK tkey_race dn_attack_value', 'CK tkey_region'):
            columns = ','.join(re.findall(r'\[(\w+)\]', expr))
            for event, guard in [('INSERT', '-'), ('UPDATE', columns)]:
                triggers[t, event, f'check_{t}_{event}', guard].append(
                    f"SELECT RAISE(ABORT, '{r['object']}') WHERE NOT {expr.replace('[', 'NEW.[')};")
            continue
        constraints[t].append('CHECK ' + expr)

sql = {(r['snapshot'], r['table'].lower(), r['column'].lower()): r for r in rows('sql-columns')}
jet_types = {'Boolean': 'bit', 'Byte': 'byte', 'Integer': 'smallint', 'Long': 'int',
             'Currency': 'decimal', 'Single': 'real', 'Double': 'double', 'DateTime': 'datetime',
             'Text': 'varchar', 'Memo': 'text', 'OLE': 'image'}
jet_defaults = {'Yes': '1', 'True': '1', 'No': '0', 'False': '0', 'Date()': 'CURRENT_DATE',
                'Now()': 'CURRENT_TIMESTAMP', '=Now()': 'CURRENT_TIMESTAMP',
                r'\"yyyy-mm-dd\"': "'yyyy-mm-dd'"}
for r in rows('jet-columns'):
    t, c = r['table'], r['column']
    if jet(r):
        if ' ' in c:
            c = f'[{c}]'
        default = jet_defaults.get(r['default'], r['default'])
        if '/' in default and r['jet_type'] != 'Currency':
            default = '(' + default.replace('/', '.0 / ') + ')'
        checks = []
        if r['allow_empty'] == 'no':
            checks.append(f"{c} <> ''")
        rule = r['validation']
        if rule.startswith('Like'):
            checks.append(f'length({c}) >= 4')
        elif rule != '-':
            rule = rule.replace('Or -1', 'Or =-1')
            checks.append(re.sub(r'(^| And | Or )', rf'\g<1>{c} ', rule))
        field(t, c, jet_types[r['jet_type']], r['required'] == 'yes', r['auto'] == '1',
              default, int(r['jet_size']) if r['jet_type'] == 'Text' else 0, checks)
    elif r['snapshot'] == 'engine' and source(r) in native:
        # Retain February ordinals, including the building field omitted in May.
        if (t, c) == ('tkey_building', 'fi_creation_origin'):
            field(t, c, 'smallint', False, False, '1')
            continue
        col = sql[native[source(r)], t.lower(), c.lower()]
        kind = col['type']
        width = int(r['width']) if kind in ('char', 'varchar', 'nvarchar') else 0
        obj = col['default_object']
        field(t, c, kind, int(col['typestat']) & 1, col['colstat'] == '1',
              defaults[obj] if obj != '-' else '-', width)

for r in rows('mysql-columns'):
    if not (t := mysql(r)):
        continue
    c, d = r['column'], r['definition']
    kind, size = re.match(r'(\w+)(?:\((\d+))?', d).groups()
    if 'unsigned' in d:
        assert kind == 'tinyint'
        kind = 'byte'
    default = re.search(r"default ('[^']*'|\w+)", d, re.I)
    field(t, c, kind, 'NOT NULL' in d, 'auto_increment' in d.lower(),
          default[1] if default else '-', int(size) if kind in ('char', 'varchar') else 0)
    if 'on update' in d:
        triggers[t, 'UPDATE', 'stamp_' + t, '-'].append(
            f'UPDATE {t} SET {c} = CURRENT_TIMESTAMP WHERE rowid = NEW.rowid AND NEW.{c} IS OLD.{c};')

enabled = {(r['snapshot'], r['object']) for r in rows('sql-enforcement')
           if r['kind'] == 'F' and r['enabled'] == '1'}
relations = defaultdict(list)
for r in rows('sql-relations'):
    if r['snapshot'] == native.get(source(r)) and (r['snapshot'], r['constraint']) in enabled:
        relations[r['table'], r['constraint'], r['parent'], 0].append(r)
for r in rows('jet-relations'):
    flags = int(r['flags'])
    if jet(r) and not flags & 2:
        relations[r['table'], r['relationship'], r['parent'], flags].append(r)
for (t, _, parent, flags), pairs in relations.items():
    cols = ','.join(p['column'] for p in pairs)
    refs = ','.join(p['parent_column'] for p in pairs)
    fk = f'FOREIGN KEY ({cols}) REFERENCES {parent} ({refs})'
    if flags & 256:
        fk += ' ON UPDATE CASCADE'
    if flags & 4096:
        fk += ' ON DELETE CASCADE'
    constraints[t].append(fk)
constraints['tkey_building'].append('FOREIGN KEY (fi_creation_origin) REFERENCES tfix_creation_origin (id_creation_origin)')

for r in rows('sql-trigger-effects'):
    t, event, name, guard = r['table'], r['event'], r['trigger'], r['update_of']
    action, target = r['action'], r['target']
    pairs = list(zip(r['columns'].split(','), r['target_columns'].split(','), strict=True))
    row = 'NEW' if action.startswith('require') else 'OLD'
    where = ' AND '.join(f'{dst} = {row}.{src}' for src, dst in pairs)
    if action == 'delete':
        stmt = f'DELETE FROM {target} WHERE {where};'
    elif action == 'propagate':
        assignments = ', '.join(f'{dst} = NEW.{src}' for src, dst in pairs)
        stmt = f'UPDATE {target} SET {assignments} WHERE {where};'
    else:
        condition = {'require': 'NOT ', 'restrict': '',
                     'require-if-not-null': f'NEW.{pairs[0][0]} IS NOT NULL AND NOT '}[action]
        msg = f"{r['error']} {name}:{r['step']} {target}"
        stmt = f"SELECT RAISE(ROLLBACK, '{msg}') WHERE {condition}EXISTS (SELECT 1 FROM {target} WHERE {where});"
    triggers[t, event, name, guard].append(stmt)

assert len(tables) == 509 and len(fields) == 564
assert sum(map(len, triggers.values())) == 3239 + 2 + 6
for t, r in tables.items():
    assert len(fields[t]) == int(r['fields']), t
ddl = ['-- Generated by tools/schema.py. See SCHEMA.md for sources and mapping choices.']
for t, columns in sorted(fields.items()):
    if t in keys:
        constraints[t].insert(0, f'PRIMARY KEY ({keys[t]})')
    ddl.append(f'\nCREATE TABLE {t} (\n    ' + ',\n    '.join(columns + constraints[t]) + '\n) STRICT;')
    for i, (cols, unique) in enumerate(dict.fromkeys(indexes[t])):
        name = f'ix_{t}_{i}'
        ddl.append(f"CREATE {'UNIQUE ' if unique else ''}INDEX {name} ON {t} ({cols});")
        # SQL Server counts NULL as a value for uniqueness. Keep the ordinary
        # index for lookups and cover only NULL-bearing keys in a partial index.
        if unique and t in tables and tables[t]['source'] in native:
            cols = cols.split(',')
            nullable = [c for c in cols if not int(sql[native[tables[t]['source']], t.lower(), c.lower()]['typestat']) & 1]
            if nullable:
                where = ' OR '.join(f'{c} IS NULL' for c in nullable)
                # The only composite case is movement's two integer references.
                key = '1' if len(cols) == 1 else ', '.join(f'{c} IS NULL, ifnull({c},0)' for c in cols)
                ddl.append(f'CREATE UNIQUE INDEX {name}_null ON {t} ({key}) WHERE {where};')

# SQLite UPDATE OF is a trigger-level guard, unlike SQL Server UPDATE(column).
ddl.append('\n-- Snapshot boundary: install write triggers after loading historical rows.')
for (t, event, name, guard), statements in triggers.items():
    if guard != '-':
        name += '__' + guard.replace(',', '_')
        event += ' OF ' + guard
    timing = 'BEFORE' if name.startswith('check_') else 'AFTER'
    ddl.append(f'\nCREATE TRIGGER {name} {timing} {event} ON {t} BEGIN')
    ddl.extend('    ' + statement for statement in statements)
    ddl.append('END;')

# CREATE TRIGGER alone does not resolve the SQL in its body, and SQLite silently
# accepts nonexistent UPDATE OF columns. Check both before emitting the schema.
schema = '\n'.join(ddl)
db = sqlite3.connect(':memory:', cached_statements=0)
db.executescript('PRAGMA foreign_keys=ON;\n' + schema)
for t in fields:
    names = [r[1] for r in db.execute(f'PRAGMA table_info({t})')]
    assignments = ','.join(f'[{c}]=[{c}]' for c in names)
    db.execute(f'EXPLAIN INSERT INTO {t} DEFAULT VALUES')
    db.execute(f'EXPLAIN UPDATE {t} SET {assignments}')
    db.execute(f'EXPLAIN DELETE FROM {t}')
for t, _, _, guard in triggers:
    if guard != '-':
        names = {r[1].lower() for r in db.execute(f'PRAGMA table_info({t})')}
        assert set(guard.lower().split(',')) <= names, (t, guard)
db.close()
print(schema)

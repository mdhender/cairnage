"""Run from the Cairnage root: python3 tools/test_exchange.py /path/to/pbem"""
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path


if __name__ == '__main__':
    pbem = Path(sys.argv[1]).resolve(strict=True)
    with tempfile.TemporaryDirectory() as tmp:
        overlay = Path(tmp) / 'overlay.json'
        # Reuse the real server, disposable database and in-memory mailer without
        # changing the Exchange checkout or adding it to Cairnage's dependencies.
        overlay.write_text(json.dumps({'Replace': {
            str(pbem / 'cmd/pbemd/cairnage_test.go'): str(Path('tools/testdata/cairnage_test.go').resolve())
        }}))
        subprocess.run(['go', 'test', '-overlay', overlay, './cmd/pbemd', '-count=1',
                        '-run', '^TestCairnageExchange$', '-v'], cwd=pbem, check=True,
                       env=dict(os.environ, CAIRNAGE_ROOT=str(Path.cwd())))

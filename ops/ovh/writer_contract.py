"""Validate the loaded writer configuration before accepting a release."""
import hashlib
import os
from pathlib import Path
import stat
import subprocess

HELPER = Path('/usr/local/libexec/gumchord-writer.py')
HELPER_SHA256 = '3810caac7a95941757f8861a6fb2a006e165130a36151c292bcea4625ae677db'
ROOT_UID = 0
UNITS = {'gumchord-publications.service': 'publication', 'gumchord-charts.service': 'charts'}
PROPERTIES = 'ExecStart,ExecStartPre,ExecStartPost,NeedDaemonReload,FragmentPath,DropInPaths,User,Group'


def validate(base):
    fd = os.open(HELPER, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC)
    with os.fdopen(fd, 'rb') as helper:
        info = os.fstat(helper.fileno())
        if (not stat.S_ISREG(info.st_mode) or info.st_uid != ROOT_UID or
                info.st_mode & 0o022 or info.st_nlink != 1 or info.st_size > 16384 or
                hashlib.sha256(helper.read(16385)).hexdigest() != HELPER_SHA256):
            raise RuntimeError('Unreviewed writer helper')
    for name, action in UNITS.items():
        result = subprocess.run(['systemctl', 'show', name, '--property=' + PROPERTIES],
                                capture_output=True, text=True, check=True, timeout=5)
        lines = [line.split('=', 1) for line in result.stdout.splitlines() if line]
        if any(len(line) != 2 for line in lines) or len({line[0] for line in lines}) != len(lines):
            raise RuntimeError('Malformed writer properties')
        values = dict(lines)
        expected = {'User': 'gumchord', 'Group': 'gumchord', 'NeedDaemonReload': 'no',
                    'FragmentPath': '/etc/systemd/system/' + name, 'DropInPaths': '',
                    'ExecStartPre': '', 'ExecStartPost': ''}
        required = set(PROPERTIES.split(',')) - {'ExecStartPre', 'ExecStartPost'}
        if (set(values) - set(PROPERTIES.split(',')) or required - set(values) or
                any(values.get(k, '') != v for k, v in expected.items())):
            raise RuntimeError('Unreviewed loaded writer unit')
        command = f'/usr/bin/python3 -I {HELPER} {action}'
        import re
        match = re.fullmatch(r'\{ path=/usr/bin/python3 ; argv\[\]=([^;]+) ; ignore_errors=no ; [^{}]* \}',
                             values.get('ExecStart', ''))
        if not match or match.group(1) != command:
            raise RuntimeError('Writer does not use the reviewed mutex helper')
    settings = {}
    for line in (base / 'config/.env').read_text().splitlines():
        if line and not line.startswith('#'):
            key, value = line.split('=', 1)
            if key in settings:
                raise RuntimeError('Duplicate production configuration')
            settings[key] = value
    if (settings.get('APP_ENV') != 'production' or
            settings.get('GUMCHORD_WRITER_LOCK_PATH') != str(base / 'shared/publication.lock') or
            settings.get('GUMCHORD_WRITER_LOCK_FD', '')):
        raise RuntimeError('Application writer coordination is not configured')

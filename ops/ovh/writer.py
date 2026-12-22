#!/usr/bin/env python3
"""Coordinate installed one-shot writers and hand their mutex to the Go command."""
import fcntl
import os
from pathlib import Path
import stat
import sys

BASE = Path('/srv/gumchord-production')
COMMANDS = {
    'publication': ['publication:tick', '--apply'],
    'charts': ['charts:sync'],
    'check': ['writer:check'],
}


def validate_lock(path, fd):
    current, opened = path.lstat(), os.fstat(fd)
    for info in (current, opened):
        if (not stat.S_ISREG(info.st_mode) or info.st_nlink != 1 or
                info.st_uid != os.geteuid() or info.st_mode & 0o022):
            raise RuntimeError('Untrusted writer mutex')
    if (current.st_dev, current.st_ino) != (opened.st_dev, opened.st_ino):
        raise RuntimeError('Writer mutex changed')


def require_no_hold(base):
    try:
        (base / 'shared/deployment-maintenance.json').lstat()
    except FileNotFoundError:
        return
    raise RuntimeError('Writes held for deployment')


def run(base, action):
    arguments = COMMANDS[action]
    require_no_hold(base)
    path = base / 'shared/publication.lock'
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC)
    try:
        validate_lock(path, fd)
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        validate_lock(path, fd)
        require_no_hold(base)
        os.set_inheritable(fd, True)
        env = dict(os.environ)
        env['GUMCHORD_WRITER_LOCK_PATH'] = str(path)
        env['GUMCHORD_WRITER_LOCK_FD'] = str(fd)
        binary = str(base / 'current/gumchord')
        os.execve(binary, [binary, *arguments], env)
        raise RuntimeError('Writer command did not execute')
    finally:
        os.close(fd)


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in COMMANDS:
        return 64
    try:
        run(BASE, sys.argv[1])
    except (OSError, RuntimeError):
        print('Writer busy or coordination unavailable; no command executed.', file=sys.stderr)
        return 75


if __name__ == '__main__':
    raise SystemExit(main())

import fcntl
import hashlib
import importlib.util
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from types import SimpleNamespace


def load(name):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(name + '.py'))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


writer = load('writer')
contract = load('writer_contract')


class WritersTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        (self.base / 'shared').mkdir()
        (self.base / 'config').mkdir()
        self.lock = self.base / 'shared/publication.lock'
        self.lock.touch(mode=0o600)
        self.helper = self.base / 'writer.py'
        self.helper.write_bytes(Path(writer.__file__).read_bytes())
        self.helper.chmod(0o644)
        (self.base / 'config/.env').write_text('APP_ENV=production\nGUMCHORD_WRITER_LOCK_PATH=' + str(self.lock) + '\n')

    def properties(self, name, action):
        return {'User': 'gumchord', 'Group': 'gumchord', 'NeedDaemonReload': 'no',
                'FragmentPath': '/etc/systemd/system/' + name, 'DropInPaths': '',
                'ExecStart': '{ path=/usr/bin/python3 ; argv[]=/usr/bin/python3 -I ' + str(self.helper) + ' ' + action + ' ; ignore_errors=no ; start_time=[n/a] ; }'}

    def validate(self, change=None):
        def show(args, **kwargs):
            name = args[2]
            values = self.properties(name, contract.UNITS[name])
            if change:
                change(name, values)
            return SimpleNamespace(stdout='\n'.join(k + '=' + v for k, v in values.items()))
        with patch.object(contract, 'HELPER', self.helper), patch.object(contract, 'ROOT_UID', os.geteuid()), patch.object(contract.subprocess, 'run', side_effect=show):
            contract.validate(self.base)

    def test_reviewed_helper_hash_and_both_loaded_writers(self):
        self.assertEqual(hashlib.sha256(self.helper.read_bytes()).hexdigest(), contract.HELPER_SHA256)
        self.validate()
        for field, value in [('DropInPaths', '/unreviewed.conf'), ('NeedDaemonReload', 'yes'), ('ExecStartPre', 'other'), ('User', 'root'), ('ExecStart', '/old/unlocked-command')]:
            with self.subTest(field=field), self.assertRaises(RuntimeError):
                self.validate(lambda name, values: values.update({field: value}) if name == 'gumchord-charts.service' else None)

    def test_modified_helper_or_missing_application_config_is_rejected(self):
        self.helper.write_text(self.helper.read_text() + '\n# changed\n')
        with self.assertRaises(RuntimeError):
            self.validate()
        self.helper.write_bytes(Path(writer.__file__).read_bytes())
        (self.base / 'config/.env').write_text('APP_ENV=production\n')
        with self.assertRaises(RuntimeError):
            self.validate()

    def test_missing_required_or_unexpected_properties_fail_closed(self):
        for key in ['User', 'Group', 'NeedDaemonReload', 'FragmentPath', 'DropInPaths', 'ExecStart']:
            with self.subTest(key=key), self.assertRaises(RuntimeError):
                self.validate(lambda name, values: values.pop(key))
        with self.assertRaises(RuntimeError):
            self.validate(lambda name, values: values.update(Unexpected='value'))

    def test_deployment_mutex_blocks_every_wrapper(self):
        with self.lock.open('rb') as locked:
            fcntl.flock(locked, fcntl.LOCK_EX | fcntl.LOCK_NB)
            for action in writer.COMMANDS:
                with self.subTest(action=action), patch.object(writer.os, 'execve') as execute, self.assertRaises(BlockingIOError):
                    writer.run(self.base, action)
                execute.assert_not_called()

    def test_child_inherits_same_locked_inode_and_failure_releases_it(self):
        before = self.lock.stat()
        for action in writer.COMMANDS:
            def execute(binary, argv, env):
                fd = int(env['GUMCHORD_WRITER_LOCK_FD'])
                self.assertTrue(os.get_inheritable(fd))
                self.assertEqual(os.fstat(fd).st_ino, before.st_ino)
                self.assertEqual(env['GUMCHORD_WRITER_LOCK_PATH'], str(self.lock))
                self.assertEqual(argv[1:], writer.COMMANDS[action])
                with self.lock.open('rb') as independent:
                    with self.assertRaises(BlockingIOError):
                        fcntl.flock(independent, fcntl.LOCK_EX | fcntl.LOCK_NB)
                raise OSError('synthetic exec failure')
            with patch.object(writer.os, 'execve', side_effect=execute), self.assertRaises(OSError):
                writer.run(self.base, action)
            with self.lock.open('rb') as available:
                fcntl.flock(available, fcntl.LOCK_EX | fcntl.LOCK_NB)
        self.assertEqual(self.lock.stat().st_ino, before.st_ino)
        self.assertEqual(self.lock.stat().st_uid, before.st_uid)
        self.assertEqual(self.lock.stat().st_mode, before.st_mode)

    def test_stale_hold_and_untrusted_mutex_never_execute(self):
        hold = self.base / 'shared/deployment-maintenance.json'
        hold.symlink_to('missing')
        with patch.object(writer.os, 'execve') as execute, self.assertRaises(RuntimeError):
            writer.run(self.base, 'publication')
        execute.assert_not_called()
        hold.unlink()
        self.lock.chmod(0o666)
        with patch.object(writer.os, 'execve') as execute, self.assertRaises(RuntimeError):
            writer.run(self.base, 'publication')
        execute.assert_not_called()
        self.lock.unlink()
        with self.assertRaises(FileNotFoundError):
            writer.run(self.base, 'charts')
        self.assertFalse(self.lock.exists())


if __name__ == '__main__':
    unittest.main()

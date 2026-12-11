import gzip
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('build_release', Path(__file__).with_name('build-release.py'))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)
COMMIT = 'a' * 40
MIGRATION = '2026_12_08_090000_create_chord_workflow'


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix='gumchord-offline-release-test-')
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.binary = self.root / 'gumchord'
        # Synthetic ELF header only. Never execute a binary or contact a server.
        binary = bytearray(64)
        binary[:7] = b'\x7fELF\x02\x01\x01'
        binary[16:18] = (2).to_bytes(2, 'little')
        binary[18:20] = (62).to_bytes(2, 'little')
        binary[52:54] = (64).to_bytes(2, 'little')
        self.binary.write_bytes(binary)
        self.public = self.root / 'public'
        (self.public / 'assets').mkdir(parents=True)
        for name in ['site.css', 'site.mjs', 'admin.mjs']:
            (self.public / 'assets' / name).write_text('/* synthetic */')
        self.migrations = self.root / 'migrations.go'
        self.migrations.write_text('Name: "' + MIGRATION + '"')
        self.output = self.root / 'candidate.tgz'

    def build(self, **changes):
        args = dict(binary=self.binary, public=self.public, migrations=self.migrations, commit=COMMIT, output=self.output)
        args.update(changes)
        return release.build_release(**args)

    def test_receiver_contract_and_deterministic_package(self):
        report = self.build()
        data = self.output.read_bytes()
        self.assertEqual(report['sha256'], hashlib.sha256(data).hexdigest())
        self.assertEqual(report['files'], 5)
        with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as archive:
            members = archive.getmembers()
            self.assertEqual({item.name for item in members}, release.REQUIRED | {'gumchord', 'release.json'})
            self.assertTrue(all(item.isfile() for item in members))
            self.assertTrue(all(item.uid == 0 and item.gid == 0 and item.mtime == 0 for item in members))
            self.assertEqual(archive.getmember('gumchord').mode, 0o755)
            manifest = json.load(archive.extractfile('release.json'))
            self.assertEqual(manifest, {'commit': COMMIT, 'binary_sha256': hashlib.sha256(self.binary.read_bytes()).hexdigest(), 'migrations': [MIGRATION]})
            self.assertEqual(archive.extractfile('gumchord').read(), self.binary.read_bytes())
        self.assertNotIn(str(self.root).encode(), gzip.decompress(data))
        other = self.root / 'second.tgz'
        self.build(output=other)
        self.assertEqual(other.read_bytes(), data)

    def test_packager_does_not_use_network_or_external_commands(self):
        with patch('socket.socket', side_effect=AssertionError('network forbidden')), patch('subprocess.Popen', side_effect=AssertionError('execution forbidden')):
            self.build()

    def test_invalid_commit_and_migration_names_refuse_output(self):
        for commit in ['main', 'a' * 39, 'A' * 40, '../' + COMMIT]:
            with self.subTest(commit=commit), self.assertRaises(ValueError):
                self.build(commit=commit)
        for content in ['', 'Name: "../invalid"', 'Name: "' + MIGRATION + '"\nName: "' + MIGRATION + '"']:
            self.migrations.write_text(content)
            with self.subTest(content=content), self.assertRaises(ValueError):
                self.build()
        self.assertFalse(self.output.exists())

    def test_wrong_platform_architecture_and_incomplete_header_are_rejected(self):
        original = self.binary.read_bytes()
        wrong_machine = bytearray(original)
        wrong_machine[18:20] = (183).to_bytes(2, 'little')
        for data in [b'not ELF', b'\x7fELF', bytes(wrong_machine), b'\xcf\xfa\xed\xfe' + original[4:]]:
            self.binary.write_bytes(data)
            with self.subTest(data=data[:8]), self.assertRaises(ValueError):
                self.build()
        self.assertFalse(self.output.exists())

    def test_missing_required_assets_and_private_or_unsupported_files_are_rejected(self):
        asset = self.public / 'assets/site.css'
        asset.unlink()
        with self.assertRaises(ValueError):
            self.build()
        asset.write_text('/* synthetic */')
        for name in ['.env', 'production.env', 'catalogue.sqlite', 'report.json', 'secret.txt']:
            path = self.public / name
            path.write_text('synthetic forbidden input')
            with self.subTest(name=name), self.assertRaises(ValueError):
                self.build()
            path.unlink()
        (self.public / '.private').mkdir()
        with self.assertRaises(ValueError):
            self.build()
        self.assertFalse(self.output.exists())

    def test_symlink_files_roots_and_nested_directories_are_rejected(self):
        for argument, path in [('binary', self.binary), ('migrations', self.migrations), ('public', self.public)]:
            link = self.root / ('linked-' + argument)
            link.symlink_to(path, target_is_directory=path.is_dir())
            with self.subTest(argument=argument), self.assertRaises(ValueError):
                self.build(**{argument: link})
        link = self.public / 'assets/linked.css'
        link.symlink_to(self.public / 'assets/site.css')
        with self.assertRaises(ValueError):
            self.build()
        link.unlink()
        (self.public / 'linked-assets').symlink_to(self.public / 'assets', target_is_directory=True)
        with self.assertRaises(ValueError):
            self.build()
        self.assertFalse(self.output.exists())

    def test_receiver_size_and_member_limits_are_enforced(self):
        with patch.object(release, 'MAX_BYTES', 128), self.assertRaises(ValueError):
            self.build()
        with patch.object(release, 'MAX_MEMBERS', 4), self.assertRaises(ValueError):
            self.build()
        self.assertFalse(self.output.exists())

    def test_existing_output_or_symlink_is_never_overwritten(self):
        self.output.write_bytes(b'preserve existing data')
        with self.assertRaises(FileExistsError):
            self.build()
        self.assertEqual(self.output.read_bytes(), b'preserve existing data')
        self.output.unlink()
        self.output.symlink_to(self.binary)
        original = self.binary.read_bytes()
        with self.assertRaises(FileExistsError):
            self.build()
        self.assertEqual(self.binary.read_bytes(), original)
        self.assertEqual(list(self.root.glob('.gumchord-package-*')), [])

    def test_output_cannot_be_created_in_the_public_asset_tree(self):
        with self.assertRaises(ValueError):
            self.build(output=self.public / 'release.tgz')
        self.assertFalse((self.public / 'release.tgz').exists())

    def test_changed_input_is_rejected_before_packaging(self):
        info = self.binary.stat()
        opened = type('Info', (), {'st_dev': info.st_dev, 'st_ino': info.st_ino, 'st_size': info.st_size, 'st_mtime_ns': 0})()
        changed = type('Info', (), {'st_size': info.st_size, 'st_mtime_ns': 1})()
        with patch.object(release.os, 'fstat', side_effect=[opened, changed]), self.assertRaises(ValueError):
            release.regular_bytes(self.binary)

    def test_oversized_compressed_output_is_not_published(self):
        self.assertEqual(release.MAX_UPLOAD_BYTES, 100 * 1024 * 1024)
        self.assertEqual(release.MAX_BYTES, 150 * 1024 * 1024)
        with patch.object(release.gzip, 'compress', return_value=b'x' * 1025), patch.object(release, 'MAX_UPLOAD_BYTES', 1024), self.assertRaises(ValueError):
            self.build()
        self.assertFalse(self.output.exists())

    def test_compressed_upload_bound_is_independent_from_uncompressed_input_bound(self):
        with patch.object(release.gzip, 'compress', return_value=b'x' * 1024), patch.object(release, 'MAX_UPLOAD_BYTES', 1024):
            report = self.build()
        self.assertEqual(report['bytes'], 1024)
        self.assertEqual(self.output.read_bytes(), b'x' * 1024)


if __name__ == '__main__':
    unittest.main()

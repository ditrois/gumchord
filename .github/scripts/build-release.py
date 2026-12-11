"""Offline, non-uploading release packager. No database, environment or network access.

Produces the existing receiver's gumchord/release.json/public-file contract.
Does not authorize deployment or apply the migrations named in the manifest.
"""
import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import stat
import tarfile
import tempfile

MAX_MEMBERS = 500
MAX_BYTES = 150 * 1024 * 1024
MAX_UPLOAD_BYTES = 100 * 1024 * 1024
ASSET_SUFFIXES = {'.css', '.mjs', '.js', '.svg', '.png', '.jpg', '.webp', '.ico', '.woff2'}
REQUIRED = {'public/assets/site.css', 'public/assets/site.mjs', 'public/assets/admin.mjs'}
MIGRATION = re.compile(r'\d{4}_\d{2}_\d{2}_\d{6}_[a-z0-9_]+')


def regular_bytes(path):
    path = Path(path)
    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_BYTES:
        raise ValueError('Input must be a bounded regular file, not a link or device')
    # O_NOFOLLOW closes the regular-file/symlink swap window on supported hosts.
    descriptor = os.open(path, os.O_RDONLY | getattr(os, 'O_NOFOLLOW', 0))
    with os.fdopen(descriptor, 'rb') as stream:
        opened = os.fstat(stream.fileno())
        if (opened.st_dev, opened.st_ino) != (info.st_dev, info.st_ino):
            raise ValueError('Input changed during packaging')
        data = stream.read(MAX_BYTES + 1)
        after = os.fstat(stream.fileno())
        if len(data) > MAX_BYTES or (opened.st_size, opened.st_mtime_ns) != (after.st_size, after.st_mtime_ns):
            raise ValueError('Input changed or exceeds the release bound')
    return data


def release_files(binary, public, migrations, commit):
    if not re.fullmatch(r'[a-f0-9]{40}', commit):
        raise ValueError('An exact lowercase commit SHA is required')
    executable = regular_bytes(binary)
    if (len(executable) < 64 or executable[:7] != b'\x7fELF\x02\x01\x01'
            or executable[7] not in (0, 3) or int.from_bytes(executable[16:18], 'little') not in (2, 3)
            or int.from_bytes(executable[18:20], 'little') != 62
            or int.from_bytes(executable[52:54], 'little') != 64):
        raise ValueError('Build a Linux amd64 ELF binary; do not execute it here')
    names = re.findall(r'Name:\s*"([^"]+)"', regular_bytes(migrations).decode('utf-8'))
    if not names or len(names) != len(set(names)) or not all(MIGRATION.fullmatch(name) for name in names):
        raise ValueError('Migration names must be explicit, unique and valid')
    manifest = {'commit': commit, 'binary_sha256': hashlib.sha256(executable).hexdigest(), 'migrations': names}
    files = {'gumchord': executable, 'release.json': json.dumps(manifest, sort_keys=True, separators=(',', ':')).encode()}
    public = Path(public)
    if public.is_symlink() or not public.is_dir():
        raise ValueError('Public assets must be an explicit directory, not a link')
    total = sum(map(len, files.values()))
    for root, directories, filenames in os.walk(public, followlinks=False):
        directories.sort()
        for name in directories:
            if name.startswith('.') or (Path(root) / name).is_symlink():
                raise ValueError('Hidden or linked asset directories are forbidden')
        for name in sorted(filenames):
            path = Path(root) / name
            relative = path.relative_to(public)
            if any(part.startswith('.') for part in relative.parts) or path.suffix not in ASSET_SUFFIXES:
                raise ValueError('Only allowlisted public assets may enter a release')
            data = regular_bytes(path)
            total += len(data)
            files['public/' + relative.as_posix()] = data
            if len(files) > MAX_MEMBERS or total > MAX_BYTES:
                raise ValueError('Release exceeds receiver limits')
    if total > MAX_BYTES or not REQUIRED.issubset(files):
        raise ValueError('Release is oversized or required public assets are missing')
    return files, manifest


def build_release(*, binary, public, migrations, commit, output):
    output = Path(output)
    if output.resolve().is_relative_to(Path(public).resolve()):
        raise ValueError('Keep release artifacts outside the public asset tree')
    files, manifest = release_files(binary, public, migrations, commit)
    # Fixed metadata/order and no filename/timestamp in gzip; no host paths in tar.
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode='w', format=tarfile.USTAR_FORMAT) as archive:
        for name, data in sorted(files.items()):
            info = tarfile.TarInfo(name)
            info.size = len(data)
            info.mode = 0o755 if name == 'gumchord' else 0o644
            archive.addfile(info, io.BytesIO(data))
    compressed = gzip.compress(raw.getvalue(), mtime=0)
    if len(compressed) > MAX_UPLOAD_BYTES:
        raise ValueError('Compressed release exceeds the upload bound')
    # Publish atomically without replacing any existing file or symlink.
    with tempfile.TemporaryDirectory(prefix='.gumchord-package-', dir=output.parent) as directory:
        temporary = Path(directory) / 'release.tgz'
        with temporary.open('xb') as stream:
            stream.write(compressed)
        temporary.chmod(0o600)
        os.link(temporary, output)
    return {'commit': commit, 'sha256': hashlib.sha256(compressed).hexdigest(), 'bytes': len(compressed),
            'files': len(files), 'migrations': len(manifest['migrations'])}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ('binary', 'public', 'migrations', 'commit', 'output'):
        parser.add_argument('--' + name, required=True)
    args = parser.parse_args()
    try:
        report = build_release(**vars(args))
    except (OSError, ValueError):
        parser.exit(1, 'Offline release packaging refused; no deployment attempted.\n')
    print(json.dumps(report, sort_keys=True))


if __name__ == '__main__':
    main()

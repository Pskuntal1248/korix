import hashlib
import json
import pathlib
import tempfile
import unittest
from unittest.mock import patch
from korix_adapter import opencode_package as package


class PackageTests(unittest.TestCase):
    def test_atomic_fixed_context_and_refusals(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            binary = root / 'binary'
            binary.write_bytes(b'fixture, not a real client')
            license_file = root / 'LICENSE'
            license_file.write_text('MIT License\nPermission is hereby granted')
            catalog = root / 'tools.json'
            catalog.write_text(json.dumps([{'name': 'submit', 'description': 'Submit', 'inputSchema': {'type': 'object'}}]))
            destination = root / 'out'
            base = 'python@sha256:' + 'a' * 64
            def build(**overrides):
                values = dict(binary=binary, license_file=license_file, catalog_file=catalog, base=base, cap=1024, destination=destination)
                values.update(overrides)
                return package.prepare(**values)
            for options in [{}, {'base': 'python:latest'}, {'cap': True}, {'cap': 0}]:
                with self.assertRaises(ValueError):
                    build(**options)
                self.assertFalse(destination.exists())
                self.assertFalse(list(root.glob('.korix-image-*')))
            binary_link = root / 'link'
            binary_link.symlink_to(binary)
            with self.assertRaises(ValueError):
                build(binary=binary_link)
            with patch.object(package, 'BINARY_SHA256', hashlib.sha256(binary.read_bytes()).hexdigest()), patch.object(package, 'LICENSE_SHA256', hashlib.sha256(license_file.read_bytes()).hexdigest()):
                self.assertEqual(build(), destination)
                with self.assertRaises(ValueError):
                    build()
            manifest = json.loads((destination / 'manifest.json').read_text())
            self.assertFalse(manifest['verified_container'])
            for name, sha in manifest['files'].items():
                self.assertEqual(hashlib.sha256((destination / name).read_bytes()).hexdigest(), sha)
            dockerfile = (destination / 'Dockerfile').read_text()
            self.assertNotIn('RUN ', dockerfile)
            self.assertIn('USER 65534:65534', dockerfile)
            self.assertIn('COPY --chmod=0555 korix_adapter',dockerfile)
            self.assertIn('COPY --chmod=0444 tools.json',dockerfile)
            self.assertIn('PYTHONPATH=/opt/korix',dockerfile)
            self.assertIn(base, dockerfile)
            self.assertIn("'--opencode-max-tokens', '1024'", (destination / 'launch.py').read_text())
            self.assertNotIn('ENTRYPOINT', dockerfile)
            self.assertEqual((destination / 'opencode').stat().st_mode & 0o777, 0o555)
            self.assertFalse(list(destination.rglob('__pycache__')))
            small=root/'small'
            with patch.object(package,'LICENSE_SHA256',hashlib.sha256(license_file.read_bytes()).hexdigest()):
                build(binary=None,build_download=True,destination=small)
            self.assertFalse((small/'opencode').exists())
            self.assertLess(sum(p.stat().st_size for p in small.rglob('*') if p.is_file()),8<<20)
            self.assertIn('RUN python3 -m korix_adapter.opencode_vendor',(small/'Dockerfile').read_text())


if __name__ == '__main__':
    unittest.main()

class VendorTests(unittest.TestCase):
    def test_exact_archive_only_and_hash_before_install(self):
        import io,tarfile
        from korix_adapter import opencode_vendor as vendor
        with tempfile.TemporaryDirectory() as temp:
            root=pathlib.Path(temp)
            archive=root/'vendor.tgz'
            binary=b'reviewed test binary'
            with tarfile.open(archive,'w:gz') as tar:
                for name,data in [('package/package.json',b'{}'),('package/bin/opencode',binary)]:
                    info=tarfile.TarInfo(name);info.size=len(data);tar.addfile(info,io.BytesIO(data))
            destination=root/'installed'
            with self.assertRaises(ValueError):vendor.install_archive(archive,destination)
            self.assertFalse(destination.exists())
            with patch.object(vendor,'ARCHIVE_SHA256',hashlib.sha256(archive.read_bytes()).hexdigest()), patch.object(vendor,'BINARY_SHA256',hashlib.sha256(binary).hexdigest()), patch.object(vendor,'BINARY_BYTES',len(binary)):
                vendor.install_archive(archive,destination)
                self.assertEqual(destination.read_bytes(),binary)
                with self.assertRaises(ValueError):vendor.install_archive(archive,destination)
                destination.unlink()
                with patch.object(vendor,'BINARY_SHA256','wrong'):
                    with self.assertRaises(ValueError):vendor.install_archive(archive,destination)
                self.assertFalse(destination.exists())


class LauncherIdentityTests(unittest.TestCase):
    def test_mismatched_binary_not_executed(self):
        from korix_adapter.opencode_client import run
        from unittest.mock import Mock
        with tempfile.TemporaryDirectory() as temp:
            path=pathlib.Path(temp)/'client'
            path.write_bytes(b'not a reviewed executable')
            with patch('korix_adapter.opencode_client.subprocess.run',Mock(side_effect=AssertionError('unreviewed binary executed'))):
                with self.assertRaises(ValueError):run(str(path),'/unused')
                link=pathlib.Path(temp)/'link';link.symlink_to(path)
                with self.assertRaises(ValueError):run(str(link),'/unused')


class LauncherEnvironmentTests(unittest.TestCase):
    def test_scrubbed_env_offline_runtime_dependency_policy(self):
        import os,subprocess
        from korix_adapter import opencode_client as client
        with tempfile.TemporaryDirectory() as temp:
            path=pathlib.Path(temp)/'client';path.write_bytes(b'fixture')
            catalog=pathlib.Path(temp)/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'Submit','inputSchema':{'type':'object'}}]))
            calls=[]
            def execute(args,**kwargs):
                calls.append((args,kwargs))
                return subprocess.CompletedProcess(args,0,stdout='1.19.5\n')
            with patch.object(client,'BINARY_BYTES',path.stat().st_size), patch.object(client,'BINARY_SHA256',hashlib.sha256(path.read_bytes()).hexdigest()), patch.object(client.subprocess,'run',execute), patch.dict(os.environ,{'KORIX_TASK':'Repair','KORIX_MODEL_MAX_TOKENS':'1024','KORIX_CONTROLLER_SOCKET':'/private','KORIX_CHAT_BASE_URL':'http://127.0.0.1:12345/v1','OPENAI_API_KEY':'must-not-inherit','NPM_TOKEN':'must-not-inherit'}):
                self.assertEqual(client.run(str(path),str(catalog)),0)
            env=calls[1][1]['env']
            self.assertNotIn('OPENAI_API_KEY',env)
            self.assertNotIn('NPM_TOKEN',env)
            for key in ['npm_config_offline','npm_config_ignore_scripts','OPENCODE_DISABLE_AUTOCOMPACT','OPENCODE_DISABLE_PROJECT_CONFIG']:
                self.assertEqual(env[key],'true')
            self.assertEqual(env['npm_config_registry'],'http://127.0.0.1:1')
            self.assertEqual(env['TMPDIR'],env['HOME'])

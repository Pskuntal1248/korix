import json,os,stat,tempfile,unittest
from pathlib import Path
from korix_adapter.companion_config import build,write
ROOT=Path(__file__).resolve().parent
class CompanionConfigTests(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.root=Path(self.temp.name);self.catalog=self.root/'tools.json';self.catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{'type':'object'}} for n in ['app_status','submit']]))
  # Canonical real executable path, not a system symlink.
  self.python=Path('/usr/bin/python3').resolve()
 def values(self):return dict(python=self.python,modules=ROOT,controller_socket=self.root/'future.sock',catalog_file=self.catalog,scope='opaque-run-1')
 def test_exact_companion_entries_no_execution_private_atomic_config(self):
  jev=build('jev',source=ROOT/'upstream_sregym',**self.values());radar=build('radar-style',**self.values())
  self.assertEqual(jev['args'][1],'korix_adapter.jev_mcp');self.assertEqual(radar['args'][1],'korix_adapter.radar_mcp');self.assertNotIn('token',str(jev).lower());self.assertFalse((self.root/'future.sock').exists())
  output=write({'jev':jev,'radar_style':radar},self.root/'mcp.json');self.assertEqual(stat.S_IMODE(output.stat().st_mode),0o400)
  with self.assertRaises(ValueError):write({},output)
 def test_unprepared_broad_or_wrong_scopes_refuse(self):
  for kwargs in [dict(source=None),dict(source=ROOT/'upstream_sregym',scope='../../other'),dict(source=ROOT/'upstream_sregym',services=['api'])]:
   values=self.values();values.update(kwargs)
   with self.assertRaises(ValueError):build('jev',**values)
  (self.root/'future.sock').write_text('not socket')
  with self.assertRaises(ValueError):build('radar-style',**self.values())
if __name__=='__main__':unittest.main()

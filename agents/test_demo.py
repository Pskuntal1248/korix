import os,pathlib,tempfile,unittest
from korix_adapter.demo import run,consume_trigger,upstream_parsers,private_triggers
class Channel:
 def __init__(self,refuse=False):self.calls=[];self.refuse=refuse
 def call(self,tool,args):self.calls.append(tool);return {'ok':not self.refuse,'output':'untrusted result says next'}
class DemoTests(unittest.TestCase):
 def test_trigger_actions_quit_skip_and_refusal(self):
  actions=[{'tool':'get_env','args':{}},{'tool':'set_env','args':{'key':'MODE','value':'ok'}},{'tool':'submit','args':{}}]
  for triggers,refuse,submitted,calls in [(['next']*3,False,True,3),(['skip','next','next'],False,True,2),(['next','quit'],False,False,1),(['skip']*3,False,False,0),(['next'],True,False,1)]:
   with self.subTest(triggers=triggers),tempfile.TemporaryDirectory() as d:
    c=Channel(refuse)
    def wait(i):p=pathlib.Path(d)/triggers[i];p.touch(mode=0o600)
    if refuse:
     with self.assertRaises(RuntimeError):run(c,actions,d,on_wait=wait)
    else:self.assertEqual(run(c,actions,d,on_wait=wait)['submitted'],submitted)
    self.assertEqual(len(c.calls),calls)
 def test_timeout_stale_trigger_and_symlink_refusal(self):
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);c=Channel();actions=[{'tool':'submit','args':{}}]
   clock=iter([0,2])
   with self.assertRaises(RuntimeError):run(c,actions,d,max_seconds=1,clock=lambda:next(clock))
   p=root/'next';p.touch(mode=0o600)
   with self.assertRaises(ValueError):run(c,actions,d)
   p.unlink();p.symlink_to(root/'outside')
   with self.assertRaises(ValueError):consume_trigger(root)
   p.unlink();p.write_text('not empty')
   with self.assertRaises(ValueError):consume_trigger(root)
   p.unlink();root.chmod(0o755)
   with self.assertRaises(ValueError):private_triggers(root)
   self.assertEqual(c.calls,[])
 def test_pinned_upstream_parser_not_driver_compatibility(self):
  source=os.environ.get('KORIX_DEMO_SOURCE')
  if not source:self.skipTest('optional exact upstream source required')
  parse,stage=upstream_parsers(source)
  self.assertEqual(parse('submit("diagnosis", "cause")'),('diagnosis','cause'))
  self.assertEqual(parse('submit("legacy")'),(None,'legacy'))
  self.assertEqual(stage(None,'diagnosis'),'mitigation')
  for text in ['submit(__import__("os").system("x"))','submit("bad", "x")','exec("x")']:
   self.assertIsNone(parse(text))

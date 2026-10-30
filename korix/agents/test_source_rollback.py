import unittest
from korix_adapter.source_rollback import SourceRollback
TOOLS=[{'name':n,'description':n,'inputSchema':{}} for n in ['read_source','write_source','rebuild_app','submit']]
class Channel:
 def __init__(self):self.value='original';self.calls=[];self.refuse=False
 def call(self,name,args):
  self.calls.append((name,args))
  if self.refuse:return {'ok':False}
  if name=='read_source':return {'ok':True,'output':self.value}
  if name=='write_source':self.value=args['content']
  return {'ok':True,'output':'confirmed fixture only'}
class SourceUndoTests(unittest.TestCase):
 def test_exact_lifo_and_rebuild_no_false_grade_or_public_content(self):
  c=Channel();j=SourceRollback(c,TOOLS,['server.py'],65536)
  for text in ['one','two']:self.assertTrue(j.call('change',{'path':'server.py','content':text})['changed'])
  self.assertNotIn('two',str(j.call('history',{})))
  for text in ['one','original']:
   result=j.call('rollback',{});self.assertEqual(c.value,text);self.assertTrue(result['requires_rebuild']);self.assertIsNone(result['repair_passed'])
  self.assertTrue(j.dirty);self.assertFalse(j.call('rebuild',{})['image_rollback']);self.assertFalse(j.dirty)
 def test_drift_and_unknown_stop_without_recovery(self):
  for mode in ['drift','refused','large']:
   c=Channel();j=SourceRollback(c,TOOLS,['server.py'],65536);j.call('change',{'path':'server.py','content':'candidate'})
   if mode=='drift':c.value='someone else'
   if mode=='refused':c.refuse=True
   if mode=='large':c.value='x'*16384
   with self.assertRaises(RuntimeError):j.call('rollback',{})
   count=len(c.calls)
   with self.assertRaises(RuntimeError):j.call('rebuild',{})
   self.assertEqual(len(c.calls),count)
 def test_scope_refuses_before_effects(self):
  c=Channel();j=SourceRollback(c,TOOLS,['server.py'],65536)
  with self.assertRaises(ValueError):j.call('change',{'path':'other.py','content':'x'})
  self.assertEqual(c.calls,[])

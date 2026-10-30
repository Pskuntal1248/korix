import unittest
from korix_adapter.mixed_rollback import MixedRollback
class MixedTests(unittest.TestCase):
 def make(self):
  class C:
   def __init__(self):self.env='bad';self.source='old';self.calls=[];self.refuse=False
   def call(self,n,a):
    self.calls.append(n)
    if self.refuse:return {'ok':False}
    if n=='get_env':return {'ok':True,'output':'MODE='+self.env}
    if n=='read_source':return {'ok':True,'output':self.source}
    if n=='set_env':self.env=a['value']
    if n=='write_source':self.source=a['content']
    return {'ok':True,'output':'accepted'}
  c=C();catalog=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','read_source','write_source','rebuild_app','submit']]
  return c,MixedRollback(c,catalog,['app.py'],65536)
 def test_one_global_lifo_and_rebuild(self):
  c,j=self.make();j.call('change_env',{'key':'MODE','value':'good'});j.call('change_source',{'path':'app.py','content':'new'});j.call('rebuild',{});self.assertFalse(j.dirty)
  j.call('rollback',{});self.assertEqual(c.source,'old');self.assertEqual(c.env,'good');self.assertTrue(j.dirty)
  j.call('rollback',{});self.assertEqual(c.env,'bad');self.assertEqual(j.entries,[]);self.assertTrue(j.dirty);j.call('rebuild',{});self.assertFalse(j.dirty)
 def test_unknown_stops_both_components(self):
  c,j=self.make();j.call('change_env',{'key':'MODE','value':'good'});c.refuse=True
  with self.assertRaises(RuntimeError):j.call('change_source',{'path':'app.py','content':'new'})
  count=len(c.calls);c.refuse=False
  with self.assertRaises(RuntimeError):j.call('rollback',{})
  self.assertEqual(len(c.calls),count)

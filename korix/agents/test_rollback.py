import unittest
from korix_adapter.rollback import EnvRollback
CATALOG=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','submit']]
class C:
 def __init__(self):self.values={'APP_MODE':'broken'};self.calls=[];self.refuse=False
 def call(self,name,args):
  self.calls.append((name,dict(args)))
  if name=='get_env':return {'ok':True,'output':''.join(k+'='+v+'\n' for k,v in self.values.items())+'(1 other variables set; names and values hidden)\n'}
  if self.refuse:return {'ok':False}
  self.values[args['key']]=args['value'];return {'ok':True,'output':'set value not echoed'}
class RollbackTests(unittest.TestCase):
 def test_confirmed_lifo_multiple_changes_and_no_values_in_history(self):
  c=C();j=EnvRollback(c,CATALOG)
  for value in ['first','second']:j.call('change',{'key':'APP_MODE','value':value})
  h=j.call('history',{});self.assertEqual(h['pending'],2);self.assertNotIn('first',str(h));self.assertNotIn('APP_MODE',str(h))
  j.call('rollback',{});self.assertEqual(c.values['APP_MODE'],'first');j.call('rollback',{});self.assertEqual(c.values['APP_MODE'],'broken');self.assertFalse(j.entries)
 def test_drift_does_not_overwrite_or_continue(self):
  c=C();j=EnvRollback(c,CATALOG);j.call('change',{'key':'APP_MODE','value':'ok'});c.values['APP_MODE']='other'
  count=len(c.calls)
  with self.assertRaises(RuntimeError):j.call('rollback',{})
  self.assertEqual(len(c.calls),count+1);self.assertEqual(c.values['APP_MODE'],'other')
  with self.assertRaises(RuntimeError):j.call('change',{'key':'APP_MODE','value':'again'})
 def test_unknown_mutation_stops_without_automatic_retry(self):
  c=C();c.refuse=True;j=EnvRollback(c,CATALOG)
  with self.assertRaises(RuntimeError):j.call('change',{'key':'APP_MODE','value':'ok'})
  self.assertEqual(len(c.calls),2);self.assertTrue(j.stopped);self.assertFalse(j.entries)
 def test_no_hidden_or_absent_value_no_reserved_or_multiline(self):
  c=C();j=EnvRollback(c,CATALOG)
  for args in [{'key':'KORIX_PRIVATE','value':'x'},{'key':'APP_MODE','value':'bad\nvalue'}]:
   with self.assertRaises(ValueError):j.call('change',args)
  self.assertFalse(c.calls)
  with self.assertRaises(RuntimeError):j.call('change',{'key':'UNKNOWN','value':'x'})

class UnknownTransportTests(unittest.TestCase):
 def test_unexpected_mutation_exception_stops_no_second_effect(self):
  class Broken(C):
   def call(self,n,a):
    if n=='set_env':self.calls.append((n,a));raise TypeError('transport malformed')
    return super().call(n,a)
  c=Broken();j=EnvRollback(c,CATALOG)
  for _ in range(2):
   with self.assertRaises(RuntimeError):j.call('change',{'key':'APP_MODE','value':'ok'})
  self.assertTrue(j.stopped);self.assertEqual(len(c.calls),2);self.assertEqual(j.entries,[])
 def test_unchanged_value_no_write_no_journal_entry(self):
  c=C();j=EnvRollback(c,CATALOG);r=j.call('change',{'key':'APP_MODE','value':'broken'})
  self.assertFalse(r['accepted']);self.assertTrue(r['unchanged']);self.assertFalse(j.stopped);self.assertEqual(len(c.calls),1)

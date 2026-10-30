import os,unittest
from korix_adapter.stratus_alerts import build
class AlertTests(unittest.TestCase):
 def test_actual_sustained_silence_and_unknown(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not source:self.skipTest('exact source required')
  clock=[0.];seen=[]
  class C:
   def call(self,n,a):seen.append((n,a));return {'ok':True,'output':'{"status":"success","data":{"alerts":[]}}'}
  oracle=build(source,C(),'app',500,clock=lambda:clock[0],sleep=lambda n:clock.__setitem__(0,clock[0]+n));r=oracle.validate();self.assertTrue(r.success);self.assertEqual(clock[0],150);self.assertGreater(len(seen),10)
  class Bad:
   def call(self,*a):return {'ok':False}
  oracle=build(source,Bad(),'app',500,clock=lambda:clock[0],sleep=lambda n:clock.__setitem__(0,clock[0]+n));self.assertIsNone(oracle.validate().success)
 def test_other_namespace_is_not_our_alert(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not source:self.skipTest('exact source required')
  class C:
   def call(self,*a):return {'ok':True,'output':'{"status":"success","data":{"alerts":[{"state":"firing","labels":{"namespace":"other"}}]}}'}
  self.assertTrue(build(source,C(),'app',500).sample().success)

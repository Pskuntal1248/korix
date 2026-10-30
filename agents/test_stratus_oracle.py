import json,unittest
from pathlib import Path
from korix_adapter.stratus_oracle import StatusOracle
SOURCE=Path(__file__).parent/'upstream_sregym'
class C:
 def __init__(self,output):self.output=output;self.calls=[]
 def call(self,name,args):self.calls.append((name,args));return {'ok':True,'output':self.output}
class OracleTests(unittest.TestCase):
 def test_actual_pinned_unknown_failed_success_representation(self):
  for output,expected in [('invalid',None),(json.dumps({'running':True,'status':'running','health':{'bad':'shape'}}),None),(json.dumps({'running':True,'status':'running','health':'mystery'}),None),(json.dumps({'running':False,'status':'exited'}),False),(json.dumps({'running':True,'status':'running'}),True)]:
   c=C(output);o=StatusOracle(SOURCE,c);r=o.sample();self.assertIs(r.success,expected);self.assertEqual(c.calls,[('app_status',{})]);self.assertIsInstance(str(r),str)
 def test_explicit_scope_and_sustained_window_deadline_not_sliding(self):
  c=C(json.dumps({'running':True,'status':'running'}));now=[0.]
  def sleep(n):now[0]+=n
  o=StatusOracle(SOURCE,c,'service_status',['api','db'],clock=lambda:now[0],sleep=sleep)
  self.assertTrue(o.validate(5,2,1).success);self.assertEqual(now[0],2);self.assertEqual(len(c.calls),6)
  self.assertIsNone(o.validate(3,5,1).success);self.assertEqual(now[0],3)
 def test_malformed_channel_envelopes_and_scopes_are_unknown_or_refused(self):
  class Malformed:
   def call(self,*args):return []
  self.assertIsNone(StatusOracle(SOURCE,Malformed()).sample().success)
  for services in [[{}],['api','api'],['../other']]:
   with self.assertRaises(ValueError):StatusOracle(SOURCE,Malformed(),'service_status',services)
 def test_no_hidden_grade_submit_or_inferred_workload_success(self):
  c=C('{}');o=StatusOracle(SOURCE,c);self.assertIsNone(o.sample().success);self.assertFalse(any(n in {'submit','evaluator','rollback'} for n,a in c.calls))
if __name__=='__main__':unittest.main()

class UnknownLatchTests(unittest.TestCase):
 def test_direct_status_oracle_cannot_retry_after_unknown_receipt(self):
  c=C('{}');o=StatusOracle(SOURCE,c)
  self.assertIsNone(o.sample().success);c.output='{"running":true,"status":"running"}'
  self.assertIsNone(o.sample().success);self.assertEqual(len(c.calls),1)

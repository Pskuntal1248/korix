import asyncio,os,pathlib,tempfile,unittest
from korix_adapter.stratus_lifecycle import load
class LifecycleTests(unittest.TestCase):
 def source(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not source:self.skipTest('exact source required')
  return source
 def test_actual_source_waits_for_controller_stage_without_grading(self):
  clock=[0.];stages=iter(['setup','setup','diagnosis'])
  async def sleep(seconds):clock[0]+=seconds
  wait=load(self.source(),lambda:next(stages),clock=lambda:clock[0],sleep=sleep)
  self.assertEqual(asyncio.run(wait('setup',{'diagnosis','mitigation','done'},10)),'diagnosis');self.assertEqual(clock[0],2)
 def test_unknown_and_timeout_stop(self):
  source=self.source();clock=[0.]
  async def sleep(seconds):clock[0]+=seconds
  wait=load(source,lambda:'error',clock=lambda:clock[0],sleep=sleep)
  with self.assertRaises(RuntimeError):asyncio.run(wait('diagnosis',{'mitigation','done'},10))
  wait=load(source,lambda:'diagnosis',clock=lambda:clock[0],sleep=sleep)
  with self.assertRaises(TimeoutError):asyncio.run(wait('diagnosis',{'mitigation','done'},2))
 def test_regressing_stage_stops_instead_of_waiting_for_recovery(self):
  clock=[0.];stages=iter(['diagnosis','setup'])
  async def sleep(seconds):clock[0]+=seconds
  wait=load(self.source(),lambda:next(stages),clock=lambda:clock[0],sleep=sleep)
  with self.assertRaises(RuntimeError):asyncio.run(wait('diagnosis',{'mitigation','done'},10))
 def test_tampered_source_refuses_before_observation(self):
  with tempfile.TemporaryDirectory() as d:
   with self.assertRaises(ValueError):load(d,lambda:self.fail('observer touched'))

class ControllerObserverTests(unittest.TestCase):
 def test_stage_only_receipts(self):
  from korix_adapter.stratus_lifecycle import controller_observer
  class C:
   def call(self,name,args):
    assert (name,args)==('benchmark_status',{})
    return {'ok':True,'output':'{"stage":"mitigation"}'}
  self.assertEqual(controller_observer(C())(),'mitigation')
 def test_unknown_or_private_fields_refuse(self):
  from korix_adapter.stratus_lifecycle import controller_observer
  class C:
   def call(self,*args):return {'ok':True,'output':'{"stage":"mitigation","grade":true}'}
  with self.assertRaises(RuntimeError):controller_observer(C())()

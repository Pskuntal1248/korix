import json,unittest
from pathlib import Path
from korix_adapter.stratus_oracle import StatusOracle
from korix_adapter.stratus_metrics import MetricsOracle
from korix_adapter.stratus_http import HTTPOracle
SOURCE=Path(__file__).parent/'upstream_sregym'
class Channel:
 def __init__(self,clock,late):self.clock=clock;self.late=late;self.calls=[]
 def call(self,name,args):
  self.calls.append((name,args))
  if self.late:self.clock[0]=5
  return {'ok':True,'output':json.dumps({'running':True,'status':'running'} if name=='app_status' else {'cpu_percent':0} if name=='app_metrics' else {'status':200,'body':'ok','truncated':False})}
class DeadlineTests(unittest.TestCase):
 def oracles(self,channel,now):
  opts={'clock':lambda:now[0],'sleep':lambda seconds:now.__setitem__(0,now[0]+seconds)}
  return [StatusOracle(SOURCE,channel,**opts),MetricsOracle(SOURCE,channel,{'cpu_percent':100},**opts),HTTPOracle(SOURCE,channel,{'path':'/','status':200},**opts)]
 def test_expired_window_latches_unknown_before_any_controller_effect(self):
  for index in range(3):
   now=[1.];c=Channel(now,False);o=self.oracles(c,now)[index]
   self.assertIsNone(o.validate(1).success);self.assertIsNone(o.sample().success);self.assertEqual(c.calls,[])
 def test_slow_success_after_deadline_is_unknown_and_not_retried(self):
  for index in range(3):
   now=[0.];c=Channel(now,True);o=self.oracles(c,now)[index]
   self.assertIsNone(o.validate(1).success);self.assertIsNone(o.sample().success);self.assertEqual(len(c.calls),1)
 def test_sustained_window_exhaustion_cannot_start_fresh_window(self):
  for index in range(3):
   now=[0.];c=Channel(now,False);o=self.oracles(c,now)[index]
   self.assertIsNone(o.validate(1,2,1).success);calls=len(c.calls)
   self.assertIsNone(o.validate(5).success);self.assertEqual(len(c.calls),calls)
 def test_invalid_window_is_configuration_error_not_observation(self):
  now=[0.];c=Channel(now,False)
  for o in self.oracles(c,now):
   for window in [-1,31,float('inf')]:
    with self.assertRaises(ValueError):o.validate(5,window)
  self.assertEqual(c.calls,[])

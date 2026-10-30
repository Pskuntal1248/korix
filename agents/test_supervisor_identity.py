import os,signal,subprocess,sys,unittest
from unittest.mock import patch
from types import SimpleNamespace
from korix_adapter.supervisor import require_wait_identity,observe_child,stop_child_group
class IdentityTests(unittest.TestCase):
 def test_runtime_support(self):require_wait_identity()
 def test_unavailable_fails_before_launch(self):
  with patch('korix_adapter.supervisor.os.waitid',None),patch('korix_adapter.supervisor.subprocess.Popen') as start:
   with self.assertRaises(ValueError):require_wait_identity()
   start.assert_not_called()
 def test_observation_never_reaps(self):
  c=SimpleNamespace(pid=123,args=['owned']);status=SimpleNamespace(si_status=7,si_code=os.CLD_EXITED)
  with patch('os.waitid',return_value=status) as w:
   self.assertEqual(observe_child(c,1),7);self.assertTrue(w.call_args.args[2]&os.WNOWAIT)
 def test_group_signal_precedes_one_reap(self):
  events=[]
  class Child:
   pid=123
   def wait(self,timeout):events.append('wait')
  with patch('os.killpg',side_effect=lambda *x:events.append('kill')):stop_child_group(Child())
  self.assertEqual(events,['kill','wait'])
 def test_kill_failure_propagates_but_reaps_once(self):
  events=[]
  class Child:
   pid=123
   def wait(self,timeout):events.append('wait')
  with patch('os.killpg',side_effect=PermissionError('denied')):
   with self.assertRaises(PermissionError):stop_child_group(Child())
  self.assertEqual(events,['wait'])
 def test_exited_leader_with_descendant_keeps_identity_until_signal(self):
  c=subprocess.Popen([sys.executable,'-c',"import subprocess,sys;subprocess.Popen([sys.executable,'-c','import time;time.sleep(10)'])"],start_new_session=True)
  try:
   self.assertEqual(observe_child(c,3),0);self.assertIsNone(c.returncode)
   self.assertIsNotNone(os.waitid(os.P_PID,c.pid,os.WEXITED|os.WNOHANG|os.WNOWAIT))
   stop_child_group(c);self.assertIsNotNone(c.returncode)
  finally:
   if c.returncode is None:stop_child_group(c)

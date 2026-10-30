import unittest
from korix_adapter.telemetry import ActionTelemetry
class C:
 def __init__(self):self.calls=[];self.ok=True
 def call(self,name,args):self.calls.append(name);return {'ok':self.ok,'output':'private-output'}
class TelemetryTests(unittest.TestCase):
 def test_value_free_durations_and_copy_not_mutable(self):
  c=C();ticks=iter([10.,10.25]);t=ActionTelemetry(c,clock=lambda:next(ticks));t.call('set_env',{'key':'PASSWORD','value':'private'})
  snapshot=t.snapshot();self.assertEqual(snapshot['events'][0]['elapsed_seconds'],.25);self.assertNotIn('PASSWORD',str(snapshot));self.assertNotIn('private',str(snapshot));snapshot['events'][0]['status']='fake';self.assertEqual(t.events[0]['status'],'accepted')
 def test_refused_unknown_and_inventory_stop_no_more_effects(self):
  c=C();t=ActionTelemetry(c,maximum=1);t.call('app_status',{})
  with self.assertRaises(RuntimeError):t.call('app_status',{})
  self.assertEqual(len(c.calls),1)
  c=C();c.ok=False;t=ActionTelemetry(c);self.assertFalse(t.call('llm',{})['ok'])
  with self.assertRaises(RuntimeError):t.call('llm',{})
  self.assertEqual(len(c.calls),1)
  c=C();ticks=iter([2.,1.]);t=ActionTelemetry(c,clock=lambda:next(ticks))
  with self.assertRaises(RuntimeError):t.call('submit',{})
  self.assertEqual(t.snapshot()['events'][0]['status'],'unconfirmed')

class UnknownExceptionTests(unittest.TestCase):
 def test_unexpected_channel_exception_latches_unconfirmed_before_future_effect(self):
  class Broken:
   def __init__(self):self.calls=0
   def call(self,*args):self.calls+=1;raise TypeError('unexpected transport shape')
  c=Broken();t=ActionTelemetry(c)
  for _ in range(2):
   with self.assertRaises(RuntimeError):t.call('set_env',{'key':'MODE','value':'ok'})
  self.assertEqual(c.calls,1);self.assertTrue(t.snapshot()['stopped']);self.assertEqual(t.snapshot()['events'][0]['status'],'unconfirmed')

class TerminalTelemetryTests(unittest.TestCase):
 def test_confirmed_submit_is_accepted_terminal_not_repair_truth(self):
  c=C();t=ActionTelemetry(c);self.assertTrue(t.call('submit',{})['ok'])
  with self.assertRaises(RuntimeError):t.call('set_env',{'key':'MODE','value':'again'})
  snapshot=t.snapshot();self.assertTrue(snapshot['stopped']);self.assertIsNone(snapshot['repair_passed']);self.assertEqual(snapshot['events'][0]['status'],'accepted');self.assertEqual(c.calls,['submit'])

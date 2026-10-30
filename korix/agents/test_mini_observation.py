import os,json,unittest
from korix_adapter.mini_observation import MiniObservation
class Channel:
 def __init__(self):self.calls=[];self.mode='broken';self.unknown=False
 def call(self,name,args):
  self.calls.append(name)
  if name=='app_status':return {'ok':True,'output':'malformed' if self.unknown else json.dumps({'running':True,'status':'running'})}
  if name=='http_get':return {'ok':True,'output':json.dumps({'status':200 if self.mode=='ok' else 503,'body':'public','truncated':False})}
  if name=='set_env':self.mode='ok'
  return {'ok':True,'output':''}
class ObservationTests(unittest.TestCase):
 def make(self,c):
  source=os.environ.get('KORIX_MINI_SRE_SOURCE')
  if not source:self.skipTest('exact pinned source required')
  return MiniObservation(c,source,[{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','http_get','set_env','submit']],10.,{'path':'/','status':200},clock=lambda:1.)
 def test_known_failure_then_repair_observes_before_terminal(self):
  c=Channel();o=self.make(c);o.observe('preflight');self.assertFalse(o.results['preflight']['http']);o.call('set_env',{'key':'APP_MODE','value':'ok'});o.call('submit',{});self.assertTrue(o.results['postflight']['http']);self.assertEqual(c.calls[-3:],['app_status','http_get','submit']);self.assertIsNone(o.snapshot()['repair_passed'])
  with self.assertRaises(RuntimeError):o.call('set_env',{})
 def test_unknown_before_inference_and_postflight_before_submission(self):
  for post in [False,True]:
   c=Channel();o=self.make(c)
   if post:o.observe('preflight')
   c.unknown=True
   with self.assertRaises(RuntimeError):o.call('submit',{}) if post else o.observe('preflight')
   before=len(c.calls)
   with self.assertRaises(RuntimeError):o.call('set_env',{})
   self.assertEqual(len(c.calls),before);self.assertNotIn('submit',c.calls);self.assertNotIn('set_env',c.calls)
 def test_deadline_stops_before_observation(self):
  c=Channel();o=self.make(c);o.deadline=1.
  with self.assertRaises(RuntimeError):o.observe('preflight')
  self.assertFalse(c.calls)

import json,unittest
from pathlib import Path
from korix_adapter.companion_router import Router
SOURCE=Path(__file__).parent/'upstream_sregym'
TOOLS=[{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','get_env','set_env','submit']]
class C:
 def __init__(self):self.calls=[];self.value='broken';self.ok=True
 def call(self,name,args):
  self.calls.append(name)
  if name=='app_status':output=json.dumps({'running':True,'status':'running'})
  elif name=='app_metrics':output=json.dumps({'cpu_percent':10})
  elif name=='get_env':output='APP_MODE='+self.value+'\n'
  elif name=='set_env':self.value=args['value'];output='accepted'
  else:output='accepted'
  return {'ok':self.ok,'output':output}
class RouterTests(unittest.TestCase):
 def test_native_radar_oracle_rollback_one_channel_no_hidden_verdict(self):
  c=C();r=Router(c,TOOLS,SOURCE,'opaque-run-1',radar=True,thresholds={'cpu_percent':100},rollback=True)
  self.assertIn('journal_rollback',{t['name'] for t in r.tools});self.assertIn('radar_topology',{t['name'] for t in r.tools})
  self.assertTrue(json.loads(r.call('oracle_weak_metrics',{})['output'])['success'])
  r.call('journal_change',{'key':'APP_MODE','value':'ok'});r.call('journal_rollback',{});self.assertEqual(c.value,'broken')
  r.call('submit',{});self.assertEqual(c.calls[-1],'submit')
  self.assertFalse(r.call('shell',{})['ok'])
 def test_stop_after_refused_effect_no_fallback_path(self):
  c=C();r=Router(c,TOOLS,SOURCE,'opaque-run-1',radar=True,rollback=True);c.ok=False
  self.assertFalse(r.call('set_env',{'key':'APP_MODE','value':'ok'})['ok']);count=len(c.calls)
  self.assertFalse(r.call('journal_change',{'key':'APP_MODE','value':'again'})['ok']);self.assertEqual(len(c.calls),count)
 def test_no_implicit_companions(self):
  with self.assertRaises(ValueError):Router(C(),TOOLS)

class TerminalBoundaryTests(unittest.TestCase):
 def test_submit_stops_native_and_local_companion_paths(self):
  c=C();r=Router(c,TOOLS,SOURCE,'opaque-run-1',radar=True,rollback=True)
  self.assertTrue(r.call('submit',{})['ok']);count=len(c.calls)
  for name,args in [('radar_topology',{}),('journal_history',{}),('app_status',{})]:self.assertFalse(r.call(name,args)['ok'])
  self.assertEqual(len(c.calls),count)

class GraphRouterTests(unittest.TestCase):
 def test_fixed_graph_radar_jev_weak_observation_one_channel(self):
  tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['service_status','service_metrics','service_logs','restart_service','submit']]
  calls=[]
  class Graph:
   def call(self,n,a):
    calls.append((n,a));return {'ok':True,'output':'{"running":true,"status":"running"}' if n=='service_status' else '{"cpu_percent":2}'}
  r=Router(Graph(),tools,SOURCE,'opaque-run-1',radar=True,jev=True,thresholds={'cpu_percent':100},service='db')
  self.assertEqual(json.loads(r.call('radar_topology',{})['output'])['services'],['db'])
  self.assertTrue(r.call('oracle_weak_metrics',{})['ok']);self.assertTrue(r.call('radar_status',{'service':'db'})['ok'])
  self.assertEqual(calls,[('service_metrics',{'service':'db'}),('service_status',{'service':'db'})])
  self.assertFalse(r.call('radar_status',{'service':'api'})['ok']);self.assertEqual(len(calls),2)
 def test_graph_rollback_not_silently_primary_app_and_bad_scope_refuse(self):
  c=C()
  for params in [{'service':'db','rollback':True},{'service':'../db','radar':True}]:
   with self.assertRaises(ValueError):Router(c,TOOLS,SOURCE,'opaque-run-1',**params)
  self.assertEqual(c.calls,[])

class SharedStopTests(unittest.TestCase):
 def test_unknown_weak_evidence_stops_other_native_and_local_routes(self):
  class Unknown(C):
   def call(self,n,a):
    self.calls.append(n);return {'ok':True,'output':'{}'}
  c=Unknown();r=Router(c,TOOLS,SOURCE,'opaque-run-1',radar=True,thresholds={'cpu_percent':100},rollback=True)
  response=r.call('oracle_weak_status',{})
  self.assertTrue(response['ok']);self.assertIsNone(json.loads(response['output'])['success'])
  for name,args in [('set_env',{'key':'APP_MODE','value':'ok'}),('journal_history',{}),('radar_topology',{}),('oracle_weak_metrics',{})]:self.assertFalse(r.call(name,args)['ok'])
  self.assertEqual(c.calls,['app_status'])
 def test_terminal_submission_from_companion_stops_entire_router(self):
  c=C();r=Router(c,TOOLS,SOURCE,'opaque-run-1',radar=True,rollback=True)
  # Exercise the exact shared channel supplied to every companion. A Jev
  # accepted mitigation calls submit here rather than the native router path.
  shared=r.routes['journal_change'][0].journal.channel
  self.assertTrue(shared.call('submit',{})['ok'])
  self.assertFalse(r.call('radar_topology',{})['ok']);self.assertFalse(r.call('get_env',{})['ok']);self.assertEqual(c.calls,['submit'])

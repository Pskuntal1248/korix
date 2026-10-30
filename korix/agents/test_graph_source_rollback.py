import json,unittest
from korix_adapter.graph_source_rollback import GraphSourceRollback
class GraphSourceTests(unittest.TestCase):
 def test_global_order_requires_rebuild(self):
  class C:
   def __init__(self):self.env='bad';self.source='old';self.calls=[]
   def call(self,n,a):
    self.calls.append(n)
    if n=='get_service_env':return {'ok':True,'output':json.dumps({'value':self.env})}
    if n=='read_source':return {'ok':True,'output':self.source}
    if n=='set_service_env':self.env=a['value']
    if n=='write_source':self.source=a['content']
    return {'ok':True,'output':'accepted'}
  c=C();catalog=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_service_env','set_service_env','read_source','write_source','rebuild_app','submit']];j=GraphSourceRollback(c,catalog,['app.py'],65536)
  j.call('change',{'path':'app.py','content':'new'});j.call('rebuild',{});self.assertFalse(j.dirty)
  j.call('set_service_env',{'service':'app','key':'MODE','value':'ok'});self.assertTrue(j.dirty)
  j.call('rollback',{});self.assertEqual(c.env,'bad');self.assertTrue(j.dirty);j.call('rollback',{});self.assertEqual(c.source,'old');self.assertEqual(j.entries,[]);j.call('rebuild',{});self.assertFalse(j.dirty)

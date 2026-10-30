"""Pinned upstream automatic_submit through an explicit controller semantic port.

No upstream HTTP protocol or successful repair claim. The original loop runs,
with fixed status/submission transport and bounded local polls. Refusals stop
instead of entering upstream's long network-retry loop. Diagnosis is explicitly
unknown, never the upstream placeholder 'yes' as an authored diagnosis.
"""
import hashlib,importlib.util,json,os
from pathlib import Path
from korix_adapter.control import controller,load_bounded
root=Path(os.environ['KORIX_AUTOSUBMIT_SOURCE']).resolve()
for name,digest in {'clients/autosubmit/autosubmit_agent.py':'3ef4c77e934aef4c31eac00c857442f72ae06df19a1ebbda88257dc57fc4b86a','LICENSE.txt':'c71e7a54574335adc1d33786d46f69350561ad2645444c4a99faea0fde56cfb2'}.items():
 p=root/name
 if p.is_symlink() or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:raise ValueError('exact reviewed upstream autosubmit source required')
# The module sets a default endpoint but never contacts it: replace its module-
# local requests reference before calling the loop. Nothing patches requests
# globally, and no caller endpoint is forwarded to a network client.
spec=importlib.util.spec_from_file_location('pinned_autosubmit',root/'clients/autosubmit/autosubmit_agent.py')
upstream=importlib.util.module_from_spec(spec);spec.loader.exec_module(upstream)
catalog=load_bounded(os.environ['KORIX_TEST_AUTOSUBMIT_CATALOG'])
if not isinstance(catalog,list) or not all(isinstance(t,dict) and isinstance(t.get('name'),str) for t in catalog):raise ValueError('fixed catalog required')
names={t['name'] for t in catalog}
if 'submit' not in names:raise ValueError('submission outside catalog')
diagnosed='submit_diagnosis' not in names
submitted=False;polls=0
class Response:
 def __init__(self,body):self.body=body
 def raise_for_status(self):pass
 def json(self):return self.body
with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
 class Transport:
  RequestException=upstream.requests.RequestException
  @staticmethod
  def get(url,*,timeout):
   global polls
   polls+=1
   if polls>3 or url!=upstream.server_url+'/status' or timeout!=10:raise RuntimeError('bounded fixed status required')
   return Response({'stage':'done' if submitted else ('mitigation' if diagnosed else 'diagnosis')})
  @staticmethod
  def post(url,*,json,timeout):
   global diagnosed,submitted
   if url!=upstream.server_url+'/submit' or timeout!=310 or not isinstance(json,dict):raise RuntimeError('fixed submission required')
   stage='mitigation' if diagnosed else 'diagnosis'
   if json!={'stage':stage,'solution':'yes' if stage=='diagnosis' else ''}:raise RuntimeError('upstream payload changed')
   tool='submit' if diagnosed else 'submit_diagnosis'
   args={} if diagnosed else {'component':'unknown','cause':'unknown'}
   result=channel.call(tool,args)
   if not result['ok']:raise RuntimeError('controller refusal stops upstream retries')
   if diagnosed:submitted=True
   else:diagnosed=True
   return Response({})
 upstream.requests=Transport
 upstream.sleep=lambda seconds:None
 upstream.automatic_submit()
 if not submitted:raise RuntimeError('negative control did not submit')
 print(__import__('json').dumps({'source':'pinned upstream automatic_submit','port':'scoped controller; no HTTP compatibility','control':'negative','submitted':True,'repair_passed':None,'polls':polls}))

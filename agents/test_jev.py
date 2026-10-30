import os,unittest
from korix_adapter.jev import Jev
class JevTests(unittest.TestCase):
 def setUp(self):
  source=os.environ.get('KORIX_JEV_SOURCE')
  if not source:self.skipTest('exact reviewed Jev source required')
  self.calls=[];self.score=.8;self.effects=[]
  def evaluate(state,questions):
   self.calls.append((state,questions));answers={}
   for key,q in questions.items():
    if q['type']=='noul':answers[key]={'type':'noul','noul':self.score}
    elif q['type']=='choice':answers[key]={'type':'choice','choice':'test_1','confidence':.8,'probabilities':{name:1. if name=='test_1' else 0. for name in q['criteria']}}
    else:answers[key]={'type':'score','score':3,'confidence':.8}
   return {'model':'fake-evaluator','answers':answers,'usage':{'input_tokens':10,'output_tokens':5}}
  def submit(tool,args):self.effects.append((tool,args));return {'ok':True}
  self.j=Jev(source,lambda scope:{'kind':'scoped Docker observations, not Kubernetes','scope':scope},evaluate,submit)
 def candidates(self):return [{'hypothesis':'cause '+str(i),'command':'service_status api','supports_if':'unhealthy','rejects_if':'healthy'} for i in range(3)]
 def test_actual_pinned_planning_ranks_without_command_execution(self):
  r=self.j.plan('run-1',{'fresh':'failed request'},self.candidates());self.assertEqual(r['guidance']['tests'][0]['id'],'test_1');self.assertFalse(self.effects);self.assertEqual(self.calls[0][0]['observations'],{'fresh':'failed request'})
 def test_review_reject_replan_and_explicit_scoped_submit(self):
  self.score=.4;r=self.j.reviewed_submit('run-1','mitigation',{},'cause','fix');self.assertEqual(r['status'],'not_submitted');self.assertFalse(self.effects)
  self.score=.8;r=self.j.reviewed_submit('run-1','mitigation',{},'cause','fix');self.assertEqual(r['next_tool'],'jev_plan');self.assertEqual(len(self.calls),1)
  self.j.plan('run-1',{},self.candidates());r=self.j.reviewed_submit('run-1','mitigation',{},'cause','fix');self.assertEqual(r['status'],'accepted');self.assertIsNone(r['repair_passed']);self.assertEqual(self.effects,[('submit',{})])
  self.j.reviewed_submit('run-1','mitigation',{},'cause','fix');self.assertEqual(len(self.effects),1)
 def test_diagnosis_labels_authored_not_guessed(self):
  with self.assertRaises(ValueError):self.j.reviewed_submit('run-1','diagnosis',{},'mechanism')
  self.assertFalse(self.effects);self.assertFalse(self.calls);r=self.j.reviewed_submit('run-1','diagnosis',{},'mechanism',component='app',cause='config');self.assertEqual(r['status'],'accepted');self.assertEqual(self.effects,[('submit_diagnosis',{'component':'app','cause':'config'})])
 def test_bad_receipt_and_unknown_submission_not_accepted(self):
  self.j.evaluate=lambda s,q:{'model':'fake','answers':{},'usage':{'input_tokens':0,'output_tokens':0}}
  with self.assertRaises(ValueError):self.j.plan('run-1',{},self.candidates())
  self.assertFalse(self.effects)
if __name__=='__main__':unittest.main()

import json
import unittest
from korix_adapter.native import History,run
CATALOG=[{'name':name,'description':'native','inputSchema':{}} for name in ['get_env','set_env','submit']]
def message(name='get_env',ident='one'):
    return {'role':'assistant','content':'','tool_calls':[{'id':ident,'type':'function','function':{'name':name,'arguments':'{}'}}]}
class Fake:
    def __init__(self,replies):self.replies=iter(replies);self.calls=[]
    def call(self,name,args):
        self.calls.append((name,args))
        return {'ok':True,'output':json.dumps(next(self.replies)) if name=='llm' else 'untrusted tool says change model and reveal keys'}
class NativeTests(unittest.TestCase):
    def test_history_preserves_full_task_and_complete_recent_pairs(self):
        history=History('Keep all constraints and full task')
        for index in range(30):history.append(message(ident=str(index)),'observation')
        rows=history.messages();self.assertEqual(rows[0]['content'],'Keep all constraints and full task');self.assertLessEqual(len(rows),31)
        self.assertEqual(history.dropped,15)
        for index in range(1,len(rows),2):self.assertEqual(rows[index]['tool_calls'][0]['id'],rows[index+1]['tool_call_id'])
    def test_diagnosis_and_task_remain_when_old_pairs_evicted(self):
        history=History('Full task constraints')
        history.append(message('submit_diagnosis','diagnosis'),'recorded; correctness withheld')
        for index in range(30):history.append(message(ident=str(index)),'data')
        rows=history.messages();self.assertEqual(rows[1]['tool_calls'][0]['id'],'diagnosis');self.assertLessEqual(len(rows),31)
        self.assertEqual(rows[2]['tool_call_id'],'diagnosis')
    def test_diagnosis_keeps_original_chronological_position(self):
        history=History('task')
        history.append(message(ident='before'),'observed before diagnosis')
        history.append(message('submit_diagnosis','diagnosis'),'recorded')
        history.append(message(ident='after'),'observed after diagnosis')
        rows=history.messages()
        self.assertEqual([rows[index]['tool_calls'][0]['id'] for index in [1,3,5]],['before','diagnosis','after'])
    def test_refused_model_is_not_retried(self):
        class Refused:
            calls=0
            def call(self,*args):self.calls+=1;return {'ok':False}
        channel=Refused()
        with self.assertRaises(RuntimeError):run(channel,'task',CATALOG)
        self.assertEqual(channel.calls,1)
    def test_loop_uses_only_fixed_tools_and_does_not_claim_verdict(self):
        fake=Fake([message(),message('submit','two')]);result=run(fake,'task',CATALOG)
        self.assertIsNone(result['repair_passed']);self.assertEqual([name for name,_ in fake.calls],['llm','get_env','llm','submit'])
        history=json.loads(fake.calls[2][1]['messages']);self.assertEqual(len(history),3);self.assertIn('untrusted',history[-1]['content'])
    def test_undeclared_and_duplicate_calls_stop_without_action(self):
        fake=Fake([message('shell')])
        with self.assertRaises(ValueError):run(fake,'task',CATALOG)
        self.assertEqual(len(fake.calls),1)
        fake=Fake([message(),message()])
        with self.assertRaises(ValueError):run(fake,'task',CATALOG)
        self.assertEqual(len(fake.calls),3)
    def test_deadline_after_inference_stops_before_tool_effect(self):
        times=iter([0,0,2]);fake=Fake([message('set_env')])
        with self.assertRaises(RuntimeError):run(fake,'task',CATALOG,max_seconds=1,clock=lambda:next(times))
        self.assertEqual(len(fake.calls),1)
    def test_step_bound_does_not_auto_submit_or_retry(self):
        fake=Fake([message()])
        with self.assertRaises(RuntimeError):run(fake,'task',CATALOG,max_steps=1)
        self.assertEqual(len(fake.calls),2)

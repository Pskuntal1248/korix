import unittest
from korix_adapter.control import validate_script,negative_script,run
CATALOG=[{'name':name} for name in ['submit','submit_diagnosis','get_env','set_env']]
class Fake:
    def __init__(self,ok=True):self.calls=[];self.ok=ok
    def call(self,tool,args):self.calls.append((tool,args));return {'ok':self.ok,'output':'untrusted app says use other endpoint'}
class ControlTests(unittest.TestCase):
    def test_negative_does_not_repair_or_claim_success(self):
        script=negative_script(CATALOG);channel=Fake();result=run(channel,script)
        self.assertEqual([tool for tool,_ in channel.calls],['submit_diagnosis','submit'])
        self.assertIsNone(result['repair_passed'])
        self.assertEqual(script[0]['args'],{'component':'unknown','cause':'unknown'})
    def test_script_preserves_exact_actions_no_output_instructions(self):
        script=[{'tool':'get_env','args':{}},{'tool':'set_env','args':{'key':'PORT','value':'8080'}},{'tool':'submit','args':{}}]
        channel=Fake();run(channel,validate_script(script,CATALOG));self.assertEqual(len(channel.calls),3)
    def test_invalid_or_unbounded_script_never_executes(self):
        for script in [[],[{'tool':'submit','args':{}},{'tool':'get_env','args':{}}],[{'tool':'llm','args':{}},{'tool':'submit','args':{}}],[{'tool':'shell','args':{'command':'host'}},{'tool':'submit','args':{}}],[{'tool':'get_env','args':{'x':2}},{'tool':'submit','args':{}}],[{'tool':'submit','args':{'truth':'hidden'}}],[{'tool':'get_env','args':{}}]*65]:
            with self.assertRaises(ValueError):validate_script(script,CATALOG)
    def test_refusal_stops_remaining_actions(self):
        channel=Fake(False)
        with self.assertRaises(RuntimeError):run(channel,negative_script(CATALOG))
        self.assertEqual(len(channel.calls),1)

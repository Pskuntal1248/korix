"""Pinned Jev planning/review core with scoped controller ports.

Not TypeSafe provider/account compatibility. A controller-owned evaluate port
must claim and settle every inference (including probes) before returning.
No hidden grader, shell, HTTP credential or Kubernetes snapshot is exposed.
"""
import ast
import hashlib
import math
from pathlib import Path

EXPECTED={'clients/jev/planning.py': '1f5bd685632e04a81fcd902a52ae077120bf610950d14f803b781d4ae4dd2402', 'clients/jev/review.py': '14a1763255b25187166f36965b77f02622e0a8945848aa4f2ecd64eeb7515163', 'LICENSE.txt': 'c71e7a54574335adc1d33786d46f69350561ad2645444c4a99faea0fde56cfb2'}


def load(root):
    root=Path(root).absolute();scope={}
    for rel,digest in EXPECTED.items():
        p=root/rel
        if any(q.is_symlink() for q in [p,*p.parents]) or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:
            raise ValueError('exact pinned Jev source and license required')
    # Only pure question/guidance functions. Do not import upstream subprocess,
    # HTTP evaluator, global environment, hidden cluster or conductor route.
    for file,names in [('planning.py',{'planning_questions','planning_guidance'}),('review.py',{'review_questions','review_guidance'})]:
        tree=ast.parse((root/'clients/jev'/file).read_text());nodes=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name in names]
        if {n.name for n in nodes}!=names:raise ValueError('missing pinned Jev core')
        for node in nodes:
            node.returns=None
            for arg in node.args.args:arg.annotation=None
        exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-jev-core','exec'),scope)
    return scope


class DiagnosticTest:
    def __init__(self,value):
        limits={'hypothesis':600,'command':1200,'supports_if':400,'rejects_if':400}
        if not isinstance(value,dict) or set(value)!=set(limits):raise ValueError('exact candidate fields required')
        for key,limit in limits.items():
            if not isinstance(value[key],str) or not 1<=len(value[key])<=limit:raise ValueError('bounded complete candidate required')
            setattr(self,key,value[key])
    def model_dump(self):return {key:getattr(self,key) for key in ['hypothesis','command','supports_if','rejects_if']}


def bounded(value,limit=16000):
    import json
    from .chat_bridge import strict_json
    encoded=json.dumps(value,separators=(',',':'),allow_nan=False)
    if len(encoded.encode())>limit:raise ValueError('bounded complete evidence required')
    return strict_json(encoded)


def validate(result,questions):
    if not isinstance(result,dict) or set(result)!={'model','answers','usage'} or not isinstance(result['model'],str) or not result['model']:
        raise ValueError('complete evaluator receipt required')
    if not isinstance(result['usage'],dict) or set(result['usage'])!={'input_tokens','output_tokens'} or any(type(v) is not int or v<0 for v in result['usage'].values()):
        raise ValueError('reported evaluator usage required; not billing authority')
    answers=result['answers']
    if not isinstance(answers,dict) or answers.keys()!=questions.keys():raise ValueError('mismatched questions')
    def number(v,lo,hi):return type(v) in (int,float) and math.isfinite(v) and lo<=v<=hi
    for key,q in questions.items():
        a=answers[key]
        if not isinstance(a,dict) or a.get('type')!=q['type']:raise ValueError('answer type mismatch')
        if q['type']=='noul':
            if not number(a.get('noul'),0,1):raise ValueError('noul out of range')
        else:
            if not number(a.get('confidence'),0,1):raise ValueError('confidence out of range')
            options=set(q['criteria']) if q['type']=='choice' else {str(i) for i in range(len(q['criteria']))}
            if q['type']=='choice' and a.get('choice') not in options:raise ValueError('unknown choice')
            if q['type']=='score' and not number(a.get('score'),0,len(options)-1):raise ValueError('score out of range')
            probs=a.get('probabilities')
            if q['type']=='choice' or probs is not None:
                if not isinstance(probs,dict) or probs.keys()!=options or any(not number(v,0,1) for v in probs.values()) or not math.isclose(sum(probs.values()),1,abs_tol=.02):raise ValueError('invalid probability distribution')
    return result


class Jev:
    def __init__(self,source,snapshot,evaluate,submit):
        self.core=load(source);self.snapshot=snapshot;self.evaluate=evaluate;self.submit=submit
        self.replan_required=set();self.accepted={}

    def plan(self,scope,observations,tests):
        if not isinstance(scope,str) or not scope or len(scope)>63:raise ValueError('bounded controller scope required')
        if not isinstance(tests,list) or not 3<=len(tests)<=5:raise ValueError('three to five competing tests required')
        tests=[DiagnosticTest(t) for t in tests]
        state=bounded({'direct_snapshot':self.snapshot(scope),'observations':observations,'candidate_tests':{f'test_{i}':t.model_dump() for i,t in enumerate(tests,1)}})
        questions=self.core['planning_questions'](tests)
        result=validate(self.evaluate(state,questions),questions)
        guidance=self.core['planning_guidance'](result,tests)
        if guidance.get('tests'):self.replan_required.discard(scope)
        # Advice never executes proposed commands or reveals independent truth.
        return {'guidance':guidance,**result}

    def reviewed_submit(self,scope,stage,observations,diagnosis,applied_action='',component=None,cause=None):
        if stage not in {'diagnosis','mitigation'} or not isinstance(scope,str) or not scope:raise ValueError('scoped stage required')
        if (scope,stage) in self.accepted:return self.accepted[(scope,stage)]
        if scope in self.replan_required:return {'status':'not_submitted','next_tool':'jev_plan'}
        if not isinstance(diagnosis,str) or not diagnosis.strip() or (stage=='mitigation' and (not isinstance(applied_action,str) or not applied_action.strip())):
            raise ValueError('complete causal and applied-action evidence required')
        if stage=='diagnosis':
            import re
            if any(not isinstance(v,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',v) for v in [component,cause]):raise ValueError('explicit scoped diagnosis labels required')
        phase='diagnose' if stage=='diagnosis' else 'verify'
        state=bounded({'phase':phase,'direct_snapshot':self.snapshot(scope),'agent_observations':observations,'agent_hypothesis':diagnosis,'proposed_action':applied_action})
        questions=self.core['review_questions'](phase)
        result=validate(self.evaluate(state,questions),questions)
        guidance=self.core['review_guidance'](result,phase)
        if guidance['assessment']!='supported':
            self.replan_required.add(scope)
            return {'status':'not_submitted','next_tool':'jev_plan','review':guidance}
        # Labels are explicitly authored, not inferred from free text. Korix's
        # diagnosis format differs from upstream and hidden truth stays private.
        if stage=='diagnosis':
            import re
            if any(not isinstance(v,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',v) for v in [component,cause]):raise ValueError('explicit scoped diagnosis labels required')
            receipt=self.submit('submit_diagnosis',{'component':component,'cause':cause})
        else:receipt=self.submit('submit',{})
        if not isinstance(receipt,dict) or receipt.get('ok') is not True:
            raise RuntimeError('controller acceptance unconfirmed; do not retry blindly')
        accepted={'status':'accepted','stage':stage,'review':guidance,'repair_passed':None}
        self.accepted[(scope,stage)]=accepted;return accepted

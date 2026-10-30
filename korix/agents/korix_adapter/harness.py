"""Pinned SREGym harness helpers with explicit Korix controller boundaries.

Uses the actual identity/stage/token helpers, not a renamed primary agent.
No environment/problem identity fallback enters model text. Reported client
usage is separate from authoritative controller billing and never settles it.
"""
import hashlib
import types
from pathlib import Path
import re

EXPECTED={
 'clients/harness/problem_id.py':'153ec37b21b774bcf760055150a35071640adad61e6964b8431a45802fbb2e7c',
 'clients/harness/token_usage.py':'05da62035e8e5d4772a49bf55e5f935d7cf56228a04ac72c9e5fc5928f441d58',
 'clients/harness/stages.py':'9494ed5af3180fbbfecc9aa1f098a680d3f875c6d90030b506dba1e1dc1a94c9',
 'LICENSE.txt':'c71e7a54574335adc1d33786d46f69350561ad2645444c4a99faea0fde56cfb2'}


def load(root):
    root=Path(root).absolute();modules={}
    for rel,digest in EXPECTED.items():
        p=root/rel
        if any(q.is_symlink() for q in [p,*p.parents]) or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:
            raise ValueError('exact pinned harness source and license required')
    for name in ['problem_id','stages','token_usage']:
        p=root/'clients/harness'/str(name+'.py')
        module=types.ModuleType('korix_pinned_harness_'+name)
        module.__file__=str(p)
        exec(compile(p.read_text(),str(p),'exec'),module.__dict__);modules[name]=module
    return modules


class Harness:
    def __init__(self,root,artifact_id):
        # Explicit opaque controller identity only. Never call upstream env or
        # problem-name fallbacks; those can expose benchmark answers to peers.
        if not isinstance(artifact_id,str) or not re.fullmatch(r'[a-z][a-z0-9-]{7,63}',artifact_id):
            raise ValueError('opaque controller artifact identity required')
        self.modules=load(root)
        self.artifact_id=self.modules['problem_id'].resolve_problem_id(cli_problem_id=artifact_id)

    def mitigation_workflow(self):
        return self.modules['stages'].mitigation_workflow('',submission_instruction=(
            'HOW TO SUBMIT:\nUse only the scoped Korix submit tool once after repair. '
            'Its receipt confirms submission, not success. Independent grading stays outside the agent. '
            'No HTTP submission, cluster endpoint or diagnosis stage is available in this mitigation-only workflow.'))

    def usage(self,records):
        # Caller must identify per-call records, not repeated cumulative totals.
        if not isinstance(records,list) or len(records)>100:
            raise ValueError('bounded distinct usage records required')
        helper=self.modules['token_usage'];normalized=[];seen=set()
        for record in records:
            if not isinstance(record,dict) or set(record)-set(helper.TOKEN_FIELDS)-{'call_id'}:
                raise ValueError('exact per-call usage record required')
            ident=record.get('call_id')
            if not isinstance(ident,str) or not 1<=len(ident)<=128 or ident in seen:
                raise ValueError('distinct bounded call identity required')
            seen.add(ident);clean={}
            for field in helper.TOKEN_FIELDS:
                value=record.get(field)
                if value is not None and (type(value) is not int or not 0<=value<=2**53-1):
                    raise ValueError('known nonnegative integer or unknown count required')
                clean[field]=value
            normalized.append(clean)
        partial=helper.aggregate_usage(normalized)
        complete={field:bool(normalized) and all(r[field] is not None for r in normalized) for field in helper.TOKEN_FIELDS}
        totals=dict(partial)
        for field in helper.TOKEN_FIELDS:
            if not complete[field]:totals[field]=None
        totals['total_tokens']=totals['input_tokens']+totals['output_tokens'] if complete['input_tokens'] and complete['output_tokens'] else None
        return {'client_reported':totals,'known_subtotals':partial,'complete':complete,
                'calls':len(records),'billing_authority':'controller-only','cost_usd':None}

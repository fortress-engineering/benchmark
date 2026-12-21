"""One registered run per call. The controller owns prompts, time, limits and evidence."""
import json
import time
import subprocess
from pathlib import Path

from campaigns.archive import fingerprint, identity, canonical
from campaigns.history import expected, receipt
from campaigns.plans import inspect_plan, now
from evaluation.accounting import charges, natural, INVALID
from evaluation.outcomes import evaluate
from execution.provider import Responses, ProviderError, post
from execution.sandbox import InfrastructureError
from execution.workspace import Workspace, EDIT, GUIDE, COMMANDS
from execution.worker import IMAGE

LIMITS={'turns','elapsed_ms','command_ms','per_output','input','output','inference_nusd',
        'allocation_nusd_per_ms','submission_limit'}


def validate_limits(limits):
    if set(limits)!=LIMITS or any(not natural(v) for k,v in limits.items()
                                 if k!='allocation_nusd_per_ms'):
        raise ValueError('incomplete or nonpositive execution budget')
    natural(limits['allocation_nusd_per_ms'])


def harness_digest():
    root=Path(__file__).resolve().parent
    return fingerprint({p.name:identity(p.read_bytes().replace(b'\r\n',b'\n'))
                        for p in root.glob('*.py')})


def interact(ws,agent,messages,limits,started,spans,submissions):
    def elapsed():
        return round(1000*(time.monotonic()-started))

    for _ in range(limits['turns']):
        used=charges(agent.requests)
        if None in (used['input'],used['output'],used['inference_nusd']):
            raise ProviderError('incomplete billing evidence')
        # UTF-8 bytes plus framing allowance deliberately overestimate normal text
        # tokenization. Enforce actual provider counts again after each response.
        reserve=len(canonical(messages))+128*len(messages)+1024
        allowance=min(limits['per_output'],limits['output']-used['output'])
        predicted=reserve*max(agent.tariff[k] for k in ('uncached','cached','writes'))+allowance*agent.tariff['output']
        if (reserve>260000 or reserve+used['input']>limits['input'] or allowance<16
                or predicted+used['inference_nusd']>limits['inference_nusd']):
            return 'submitted' if submissions else 'timeout'
        begin=elapsed()
        if begin>=limits['elapsed_ms']:
            return 'submitted' if submissions else 'timeout'
        try:
            text=agent.next(messages,allowance,(limits['elapsed_ms']-begin)/1000)
        finally:
            spans.append(['model',begin,elapsed()])
        messages.append(dict(role='assistant',content=text or '{}'))
        usage=charges(agent.requests)
        if None in (usage['input'],usage['output'],usage['inference_nusd']):
            raise ProviderError('missing billable usage')
        if elapsed()>=limits['elapsed_ms'] or any(usage[k]>limits[k] for k in
                                                     ('input','output','inference_nusd')):
            return 'submitted' if submissions else 'timeout'
        try:
            request=json.loads(text)
        except ValueError:
            request={}
        if not isinstance(request,dict):
            request={}
        action=request.get('action')
        if not isinstance(action,str):
            action=''
        if action in ('finish','submit') and isinstance(request.get('answer'),str):
            submissions.append(dict(source=ws.source,answer=request['answer'],elapsed_ms=elapsed()))
            if action=='finish' or len(submissions)>=limits['submission_limit']:
                return 'submitted'
            reply='Candidate saved. No hidden feedback. Continue checking or finish.'
        else:
            phase=('edit' if action in EDIT else 'build' if action=='build' else
                   'verify' if action in ws.commands else 'explore')
            begin=elapsed()
            remaining=min(limits['command_ms'],limits['elapsed_ms']-begin)
            if remaining<=0:
                return 'submitted' if submissions else 'timeout'
            try:
                reply=ws.call(request,remaining/1000)
            finally:
                spans.append([phase,begin,elapsed()])
        messages.append(dict(role='user',content=reply or '[empty]'))
    return 'submitted' if submissions else 'timeout'


def execute_slot(store,key,index,replacement,judge,transport,authorization=None):
    plan,d=inspect_plan(store,key)
    spec=expected(key,plan,d,index,replacement)
    run_id=fingerprint(spec)
    slot=plan['slots'][index]
    task=d['tasks'][slot['task']]
    profile=d['profiles'][slot['profile']]
    binding=d['bindings'][slot['profile']][slot['task']]
    common=d['common']
    if transport is post:
        if d['kind'] not in ('competitor','calibration') or authorization!=key:
            raise PermissionError('live calls require explicit plan-specific authorization')
    elif d['kind']!='synthetic':
        raise PermissionError('test transports are limited to synthetic plans')
    config=lambda name:json.loads(store.read(common[name]))
    limits=config('resources')
    validate_limits(limits)
    if (config('environment')['image']!=IMAGE or config('harness')!=harness_digest()
            or config('tools')!=COMMANDS or task['evaluator']!=judge.digest):
        raise ValueError('execution identity mismatch')
    rubric=store.load(task['rubric'],'rubric/1')['criteria']
    agent=Responses(config('model'),config('effort'),config('tariff'),transport)
    ws=Workspace(store,spec['baseline'],readonly=slot['task']=='comprehension',
                 commands={**COMMANDS,**json.loads(store.read(profile['tooling']))})
    messages=[dict(role='developer',content=store.read(common['instructions']).decode()+'\n'+GUIDE),
              dict(role='user',content=store.read(profile['guidance']).decode()+'\n'+
                   store.read(task['prompt']).decode())]
    if replacement:
        previous=expected(key,plan,d,index,replacement-1)
        previous_receipt=store.lookup('receipt',fingerprint(previous))
        record=store.load(previous_receipt,'receipt/1')
        if store.load(record['observation'],'observation/1')['outcome'] not in INVALID:
            raise ValueError('not replaceable')
    started_at=now()
    store.pin('start',run_id,store.save(dict(schema='start/1',inputs=spec,started=started_at)))
    spans,submissions,attempts=[],[],[]
    start=time.monotonic()
    failure=None
    try:
        outcome=interact(ws,agent,messages,limits,start,spans,submissions)
    except ProviderError as exc:
        outcome='provider_outage'
        failure=str(exc)
    except (InfrastructureError,OSError,subprocess.SubprocessError) as exc:
        outcome='infra'
        failure=type(exc).__name__
    elapsed=max(round((time.monotonic()-start)*1000),spans[-1][2] if spans else 0)
    # Hidden checks only after the entire agent conversation is over.
    review_start=time.monotonic()
    try:
        for item in submissions:
            source=item['source']
            output=store.put(item['answer'].encode())
            facts=judge(store,source,output,binding,task)
            decision=evaluate(rubric,facts,None,elapsed)
            verdict=store.save(dict(schema='judgment/1',run=run_id,source=source,
                                   output=output,evaluator=task['evaluator'],observations=facts))
            attempts.append(dict(source=source,output=output,verdict=verdict,
                                 elapsed_ms=item['elapsed_ms'],accepted=decision['accepted']))
    except Exception as exc:
        outcome='infra'
        failure='evaluator: '+type(exc).__name__
    review_ms=round((time.monotonic()-review_start)*1000)
    if outcome=='submitted':
        outcome='success' if attempts[-1]['accepted'] else 'incorrect'
    cost=limits['allocation_nusd_per_ms']
    run=dict(schema='observation/1',id=run_id,cell=slot['cell'],inputs=spec,
             transcript=store.save(dict(messages=messages,submissions=submissions,final=ws.source)),
             provider_log=store.save(agent.log),process_log=store.save(ws.processes),
             requests=agent.requests,attempts=attempts,tools=ws.tools,started=started_at,
             ended=now(),elapsed_ms=elapsed,review_ms=review_ms,controller='runner/1',spans=spans,outcome=outcome,
             compute_nusd=cost*elapsed,tool_nusd=0,research_nusd=cost*review_ms)
    if outcome=='provider_outage':
        run['tool_nusd']=None  # final request cost may be unknown
    if failure:
        run['invalidation_evidence']=store.save(dict(error=failure,time=now()))
    return receipt(store,key,index,replacement,run)

"""Secondary checkpoint/2.1 rubric. No submission, answer or acceptance is inferred.

Only the final source anchored by a completed journal checkpoint strictly before
the ceiling or a matching tool interval ending before it is eligible. Reapply
the original hidden native, scope, addition and behavioral gates independently.
Keep unavailable observations and all original outcomes. No model access.
"""
import json
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from campaigns.archive import Archive, fingerprint
from campaigns.plans import inspect_plan
from suite.judge import Judge

CAP = dict(comprehension=900000, diagnostics=1800000, development=1800000, modification=3600000)


def require(ok, message):
    if not ok:
        raise ValueError(message)


def anchor(db, run, cap):
    read = lambda k: json.loads(db.read(k))
    source = read(run['transcript'])['final']
    tip = read(run['subscription']).get('journal')
    anchors = []
    while tip:
        event = read(tip)
        if event['source'] == source and 0 <= event['elapsed_ms'] < cap:
            anchors.append(event['elapsed_ms'])
            break
        tip = event['previous']
    intervals = [(s, e) for stage, s, e in run['spans'] if stage != 'model']
    for tool, (start, end) in zip(run['tools'], intervals):
        if tool['after'] == source and 0 <= start <= end < cap:
            anchors.append(end)
    return source, max(anchors, default=None)


def replay(db, target, workers=2):
    target = Archive(target)
    require(not target.root.is_relative_to(db.root), 'separate derived archive required')
    judge = Judge(target)

    def check(ref):
        receipt = db.load(ref.read_text(), 'receipt/1')
        run = db.load(receipt['observation'], 'observation/1')
        if run['outcome'] != 'timeout':
            return None
        plan, definition = inspect_plan(db, run['inputs']['plan'])
        slot = plan['slots'][run['inputs']['index']]
        task = definition['tasks'][slot['task']]
        binding = definition['bindings'][slot['profile']][slot['task']]
        src, stamp = anchor(db, run, CAP[slot['task']])
        result = dict(run=run['id'], source=src, checkpoint_ms=stamp,
                      receipt=ref.read_text(), checks=None, original='timeout')
        if stamp is None:
            return result
        for key in (task['holdout'], binding['key'], src, binding['baseline']):
            target.put(db.read(key))
        for snap in (src, binding['baseline']):
            for digest in db.snapshot(snap).values():
                target.put(db.read(digest))
        facts = judge(target, src, target.put(b''), binding, task)
        for key in json.loads(db.read(binding['key']))['answers']:
            del facts[key]
        result['checks'] = facts
        return result

    with ThreadPoolExecutor(workers) as pool:
        rows = list(filter(None, pool.map(check, sorted((db.root/'refs/receipt').iterdir()))))
    report = dict(schema='checkpoint/2.1', rows=rows, rubric=fingerprint(Path(__file__).read_text()))
    return target.save(report)

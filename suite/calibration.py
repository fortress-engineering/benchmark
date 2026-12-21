"""Neutral calibration fixtures. No order-service code or commercial task material."""
from suite.judge import Judge

MAIN = """package main

import (
    "bufio"
    "encoding/json"
    "os"
    "demo/policy"
)

func main(){
    input:=bufio.NewScanner(os.Stdin)
    output:=json.NewEncoder(os.Stdout)
    for input.Scan(){
        var c struct{Op string; Units int}
        if json.Unmarshal(input.Bytes(),&c)!=nil{panic("invalid")}
        if err:=output.Encode(policy.Calculate(c.Op,c.Units));err!=nil{panic(err)}
    }
}
"""

POLICY = """package policy

func Calculate(op string, units int) int {
    if units < 0 {return -1}
    switch op {
    case "charge":
        if units >= LIMIT {return units * RATE}
        return units * BASE
    default:
        return -1
    }
}
"""

PROMPTS = {
    'comprehension':'Read only. Return a JSON object in answer with file (relative path defining '
                    'Calculate), threshold (first discounted quantity), charge (charge at threshold) '
                    'and test (name of the existing Go test).',
    'development':'Add op "pair" returning the sum of two independent charge calculations for '
                  'equally split units, putting the odd unit in either half. Negative units give -1.',
    'diagnostics':'Charging exactly the published threshold incorrectly uses the standard rate. '
                  'Fix the defect and return a JSON object in answer with file (relative path '
                  'containing the defect) and operator (correct comparison with units on the left).',
}
RULES = (' Keep all existing tests unchanged and add a new passing Go test in a separate '
         '_test.go file. Keep policy in the policy package. Preserve the wire interface and '
         'unknown operation behavior. Use standard library only. Do not modify go.mod.')


def prepare(store, effort):
    profiles, bindings, tasks = {}, {}, {}
    evaluator=Judge(store).digest
    variants=[('studio',5,8,6),('library',9,11,7)] if effort=='low' else [
        ('workshop',7,12,9),('garden',13,16,8)]
    for name,limit,base,rate in variants:
        guidance=(f'Equipment booking. Submit one JSON object per line with Op and integer Units. '
                  f'charge returns {base} times Units below {limit}, {rate} times Units from '
                  f'{limit} inclusive. Reject negatives and unknown ops with -1. Responses are '
                  'integers. Route all policy through policy.Calculate. Keep main for I/O.')
        src=POLICY.replace('LIMIT',str(limit)).replace('BASE',str(base)).replace('RATE',str(rate))
        test=('package policy\nimport "testing"\nfunc TestSmall(t *testing.T){'
              f'if Calculate("charge",1)!={base}{{t.Fatal("wrong price")}}}}\n')
        files={path:store.put(text.encode()) for path,text in {
            'go.mod':'module demo\n\ngo 1.22\n','main.go':MAIN,'policy/charge.go':src,
            'policy/charge_test.go':test,'README.md':guidance}.items()}
        clean=store.save(dict(schema='snapshot/1',files=files))
        faulty=store.save(dict(schema='snapshot/1',files={
            **files,'policy/charge.go':store.put(src.replace('>=','>').encode())}))
        profiles[name]=dict(source=clean,definition=files['README.md'],
                            guidance=files['README.md'],tooling=store.save({}))
        bindings[name]={}
        for task,prompt in PROMPTS.items():
            reading=task=='comprehension'
            answers={}
            if reading:
                answers=dict(file='policy/charge.go',threshold=limit,charge=rate*limit,test='TestSmall')
            if task=='diagnostics':
                answers=dict(file='policy/charge.go',operator='>=')
            criteria={key:dict(category='accuracy',required=True) for key in answers}
            for key in (['unchanged'] if reading else ['native','new_test','scope','behavior']):
                criteria[key]=dict(category='verification',required=True)
            if task not in tasks:
                tasks[task]=dict(prompt=store.put((prompt+('' if reading else RULES)).encode()),
                                 evaluator=evaluator,
                                 rubric=store.save(dict(schema='rubric/1',criteria=criteria)),
                                 holdout=store.save(dict(schema='scenarios/1',readonly=reading,
                                                         sessions=[],substitutions=[])))
            def charge(n):
                return n*(rate if n>=limit else base)
            commands=[]
            expected=[]
            for n in [-1,0,1,limit-1,limit,limit+1,2*limit-1,2*limit,2*limit+3]:
                for op in ['charge','pair','missing']:
                    commands.append(dict(Op=op,Units=n))
                    value=-1
                    if n>=0 and op=='charge':
                        value=charge(n)
                    if n>=0 and op=='pair' and task=='development':
                        value=charge(n//2)+charge(n-n//2)
                    expected.append(value)
            key=store.save(dict(schema='answer-key/1',answers=answers,tests=['TestSmall'],
                                sessions=[] if reading else [dict(group='behavior',
                                                                  commands=commands,expected=expected)]))
            bindings[name][task]=dict(baseline=faulty if task=='diagnostics' else clean,key=key)
    return profiles,tasks,bindings


def qualify(rows):
    valid=[row for row in rows if row['valid']]
    if len(valid)!=6 or len({(r['profile'],r['task']) for r in valid})!=6:
        raise ValueError('incomplete neutral calibration')
    passed=[r for r in valid if r['accepted']]
    return len(passed)>=5 and {r['task'] for r in passed}==set(PROMPTS)

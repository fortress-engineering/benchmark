"""Public qualification examples. The evaluator consumes only process I/O."""
import json
import subprocess


def run(executable, commands):
    data = ''.join(json.dumps(c) + '\n' for c in commands)
    result = subprocess.run([str(executable)], input=data, text=True, capture_output=True,
                            timeout=10, check=True)
    rows = [json.loads(line) for line in result.stdout.splitlines()]
    if len(rows) != len(commands):
        raise ValueError("one observation required per command")
    return rows


def qualify(executable):
    setup = [dict(Op='account', Customer='A', Active=True),
             dict(Op='list', SKU='X', Price=105),
             dict(Op='restock', SKU='X', Units=11),
             dict(Op='place', SKU='X', ID='1', Customer='A', Units=11)]
    operations = [('pay', 'declined', 0, 0), ('pay', 'ok', 1040, 0),
                  ('pay', 'conflict', 1040, 0), ('ship', 'ok', 1040, 0),
                  ('cancel', 'conflict', 1040, 0), ('return', 'ok', 0, 11),
                  ('return', 'conflict', 0, 11)]
    rows = run(executable, setup + [dict(Op=op, ID='1', Declined=i == 0)
                                    for i, (op, *_) in enumerate(operations)])
    if [r['Code'] for r in rows[:4]] != ['ok'] * 4:
        raise ValueError("setup rejected")
    for i, (op, code, revenue, stock) in enumerate(operations, 4):
        row = rows[i]
        state = row['State']
        if (row['Code'], state['Revenue'], state['Products']['X']['Stock']) != (code, revenue, stock):
            raise ValueError(f"incorrect observation at {i} {op}")
        if code != 'ok' and state != rows[i-1]['State']:
            raise ValueError(f"rejected command mutated state at {i}")


if __name__ == '__main__':
    import sys
    qualify(sys.argv[1])

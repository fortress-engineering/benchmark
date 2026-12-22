"""Generated controls checked by conservation and metamorphic laws."""

from random import Random
from .histories import ORGANIZATION, steps
from .delivery import RIGHTS, SETUP, EARN, FIXED
from .attendance import WORK
from .histories import POST
from commerce.build import check


def auctions(seed):
    random = Random(seed)
    bids = [
        (f"B{i}", random.randint(1, 1000000), random.choice([1, 2, 2, 7, 10, 10]))
        for i in range(20)
    ]
    volume = random.randint(1, 1000000)
    cap = sum(units for _, units, _ in bids)
    volume = min(volume, cap)
    seq = steps(
        ORGANIZATION
        + f"grid invite R Site=X Day=1 Units={volume} Amount=10 Actor=chair"
    )
    offers = [
        dict(Service="grid", Op="bid", ID=i, Ref="R", Actor=i, Units=q, Amount=p)
        for i, q, p in bids
    ]
    close = steps("""
grid clear R Actor=agent
grid book R
grid round R
""")
    for name, order in [("forward", offers), ("reverse", offers[::-1])]:
        yield f"dispatch-{seed}-{name}", seq + order + close


def installments(seed):
    random = Random(seed)
    residual = random.randint(0, 402)
    months = random.randint(1, 25)
    setup = (
        POST + WORK + RIGHTS + SETUP + EARN + FIXED.split("assets component scrap")[0]
    )
    seq = steps(
        setup
        + f"""
assets component C Ref=A Amount=403 Tax={residual} Units={months}
assets activate A Actor=buyer Key=buy
assets schedule C
"""
    )
    for d in range(1, months + 1):
        seq += steps(f"""
assets charge C
assets undo C Actor=owner
assets charge C
assets detail C Day={d}
assets close seal{d}
assets statement seal{d}
""")
    return seq + steps("assets part C")


def population():
    for seed in range(12):
        yield from auctions(seed)
        yield f"depreciation-{seed}", installments(seed)


def check_properties(records):
    for seed in range(12):
        directions = []
        for name, seq in auctions(seed):
            actual, rows = records[name]
            check(seq == actual and all(r["Code"] == "ok" for r in rows), name)
            directions.append(rows[-2:])
            book = rows[-2]["Rows"]
            _, _, _, units, _, state, _, rate = rows[-1]["Rows"]["R"].split(":")
            check(state == "allocated" and len(book) == 20, name)
            awarded = 0
            for key, line in book.items():
                supplier, q, price, won = line.split(":")
                check(supplier == key and 0 <= int(won) <= int(q), name)
                if int(price) < int(rate):
                    check(q == won, name)
                if int(price) > int(rate):
                    check(won == "0", name)
                awarded += int(won)
            check(awarded == int(units), name)
        check(directions[0] == directions[1], "arrival order")

        seq, rows = records[f"depreciation-{seed}"]
        final = rows[-1]["Rows"]["C"].split(":")
        check(
            final[4] == "mature" and final[5] == final[2] and final[6] == final[3],
            "residual",
        )
        projection = next(r["Rows"] for c, r in zip(seq, rows) if c["Op"] == "schedule")
        amounts = {
            str(c["Day"]): r["Rows"]["C"].split(":")[1]
            for c, r in zip(seq, rows)
            if c["Op"] == "detail"
        }
        check(
            amounts == projection
            and sum(map(int, amounts.values())) == int(final[7]) == 403 - int(final[2]),
            "charge conservation",
        )

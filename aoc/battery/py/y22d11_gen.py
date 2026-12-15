import random, sys
# Real inputs are built so part one's worry levels stay small; layouts whose
# part one would leave 64 bits are thrown away.
def fits(ms):
    items = [list(m[0]) for m in ms]
    for _ in range(20):
        for i, (_, op, d, t, f) in enumerate(ms):
            for old in items[i]:
                new = eval(op)
                if new > 2**62: return False
                new //= 3
                items[t if new % d == 0 else f].append(new)
            items[i] = []
    return True
for attempt in range(1000):
    random.seed(int(sys.argv[1]) * 1000 + attempt)
    primes = random.sample([2, 3, 5, 7, 11, 13, 17, 19, 23], 8)
    ms = []
    for i in range(8):
        items = [random.randint(50, 99) for _ in range(random.randint(1, 8))]
        op = "old * old" if i == 3 else random.choice([f"old * {random.randint(2, 19)}", f"old + {random.randint(1, 8)}"])
        t, f = random.sample([j for j in range(8) if j != i], 2)
        ms.append((items, op, primes[i], t, f))
    if fits(ms):
        print("\n\n".join(f"Monkey {i}:\n  Starting items: {', '.join(map(str, it))}\n  Operation: new = {op}\n  Test: divisible by {d}\n    If true: throw to monkey {t}\n    If false: throw to monkey {f}" for i, (it, op, d, t, f) in enumerate(ms)))
        break

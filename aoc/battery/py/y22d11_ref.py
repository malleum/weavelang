import sys, math, re
ms = []
for b in sys.stdin.read().strip().split("\n\n"):
    L = b.split("\n")
    items = list(map(int, re.findall(r"\d+", L[1])))
    op = L[2].split("= ")[1]
    d = int(L[3].split()[-1]); t = int(L[4].split()[-1]); f = int(L[5].split()[-1])
    ms.append([items, op, d, t, f])
def go(rounds, relief):
    items = [list(m[0]) for m in ms]; cnt = [0] * len(ms)
    M = math.prod(m[2] for m in ms)
    for _ in range(rounds):
        for i, (_, op, d, t, f) in enumerate(ms):
            for old in items[i]:
                cnt[i] += 1
                new = eval(op)
                new = new // 3 if relief else new % M
                items[t if new % d == 0 else f].append(new)
            items[i] = []
    a, b = sorted(cnt)[-2:]
    return a * b
print(go(20, True)); print(go(10000, False))

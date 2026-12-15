import sys, re
from collections import Counter
steps = []
for line in sys.stdin.read().strip().split("\n"):
    on = line.startswith("on")
    steps.append((on, tuple(map(int, re.findall(r"-?\d+", line)))))
def total(steps):
    c = Counter()
    for on, (x0, x1, y0, y1, z0, z1) in steps:
        upd = Counter()
        for (a0, a1, b0, b1, c0, c1), n in c.items():
            ix0, ix1 = max(x0, a0), min(x1, a1); iy0, iy1 = max(y0, b0), min(y1, b1); iz0, iz1 = max(z0, c0), min(z1, c1)
            if ix0 <= ix1 and iy0 <= iy1 and iz0 <= iz1:
                upd[(ix0, ix1, iy0, iy1, iz0, iz1)] -= n
        if on: upd[(x0, x1, y0, y1, z0, z1)] += 1
        c.update(upd)
    return sum((x1 - x0 + 1) * (y1 - y0 + 1) * (z1 - z0 + 1) * n for (x0, x1, y0, y1, z0, z1), n in c.items())
small = [(on, b) for on, b in steps if all(-50 <= v <= 50 for v in b)]
print(total(small)); print(total(steps))

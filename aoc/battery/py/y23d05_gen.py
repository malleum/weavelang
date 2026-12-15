import random, sys
random.seed(int(sys.argv[1]))
M = 4_000_000_000
seeds = []
for _ in range(10):
    s = random.randint(0, M); seeds += [s, random.randint(1, 500_000_000)]
out = ["seeds: " + " ".join(map(str, seeds))]
names = ["seed","soil","fertilizer","water","light","temperature","humidity","location"]
for a, b in zip(names, names[1:]):
    cuts = sorted(random.sample(range(1, M), 30))
    pts = [0] + cuts + [M]
    rows = []
    for lo, hi in zip(pts, pts[1:]):
        if random.random() < 0.85:
            rows.append(f"{random.randint(0, M)} {lo} {hi - lo}")
    random.shuffle(rows)
    out.append(f"\n{a}-to-{b} map:\n" + "\n".join(rows))
print("\n".join(out))

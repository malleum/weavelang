import random, sys
random.seed(int(sys.argv[1]))
out = []
for i in range(120):
    big = i >= 20
    R = 90000 if big else 50
    lo = [random.randint(-R, R - (20000 if big else 10)) for _ in range(3)]
    hi = [l + random.randint(1, 20000 if big else 30) for l in lo]
    out.append(("on" if random.random() < 0.6 else "off") + " " + ",".join(f"{a}={l}..{h}" for a, l, h in zip("xyz", lo, hi)))
print("\n".join(out))

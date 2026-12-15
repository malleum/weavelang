import sys
g = tuple(sys.stdin.read().split())
def north(g):
    cols = list(zip(*g)); out = []
    for col in cols:
        s = "".join(col).split("#")
        out.append("#".join("O" * p.count("O") + "." * p.count(".") for p in s))
    return tuple("".join(r) for r in zip(*out))
def rot(g):  # clockwise
    return tuple("".join(r) for r in zip(*g[::-1]))
def load(g):
    return sum((len(g) - i) * r.count("O") for i, r in enumerate(g))
print(load(north(g)))
seen = {}; i = 0; T = 1_000_000_000
while g not in seen:
    seen[g] = i
    for _ in range(4): g = rot(north(g))
    i += 1
start = seen[g]; period = i - start
left = (T - start) % period
for _ in range(left):
    for _ in range(4): g = rot(north(g))
print(load(g))

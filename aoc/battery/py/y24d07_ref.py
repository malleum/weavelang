import sys
def ok(t, xs, cat):
    acc = {xs[0]}
    for x in xs[1:]:
        nxt = set()
        for a in acc:
            for v in (a + x, a * x) + ((int(str(a) + str(x)),) if cat else ()):
                if v <= t: nxt.add(v)
        acc = nxt
    return t in acc
p1 = p2 = 0
for line in sys.stdin.read().strip().split("\n"):
    t, rest = line.split(":")
    t = int(t); xs = list(map(int, rest.split()))
    if ok(t, xs, False): p1 += t
    if ok(t, xs, True): p2 += t
print(p1); print(p2)

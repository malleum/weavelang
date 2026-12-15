import sys, json, functools
def cmp(a, b):
    if isinstance(a, int) and isinstance(b, int):
        return (a > b) - (a < b)
    if isinstance(a, int): a = [a]
    if isinstance(b, int): b = [b]
    for x, y in zip(a, b):
        c = cmp(x, y)
        if c: return c
    return (len(a) > len(b)) - (len(a) < len(b))
ps = [json.loads(l) for l in sys.stdin.read().split("\n") if l.strip()]
print(sum(i + 1 for i in range(len(ps) // 2) if cmp(ps[2*i], ps[2*i+1]) < 0))
a = 1 + sum(1 for p in ps if cmp(p, [[2]]) < 0)
b = 2 + sum(1 for p in ps if cmp(p, [[6]]) < 0)
print(a * b)

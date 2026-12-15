import sys
from functools import lru_cache
def ways(s, g):
    @lru_cache(None)
    def f(i, j):
        if i >= len(s):
            return 1 if j == len(g) else 0
        r = 0
        if s[i] in ".?":
            r += f(i + 1, j)
        if s[i] in "#?" and j < len(g):
            n = g[j]
            if i + n <= len(s) and "." not in s[i:i+n] and (i + n == len(s) or s[i+n] != "#"):
                r += f(i + n + 1, j + 1)
        return r
    return f(0, 0)
t1 = t2 = 0
for line in sys.stdin.read().split("\n"):
    if not line.strip(): continue
    a, b = line.split()
    g = tuple(map(int, b.split(",")))
    t1 += ways(a, g)
    t2 += ways("?".join([a] * 5), g * 5)
print(t1); print(t2)

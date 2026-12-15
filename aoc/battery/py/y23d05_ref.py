import sys
blocks = sys.stdin.read().strip().split("\n\n")
seeds = list(map(int, blocks[0].split()[1:]))
maps = [[tuple(map(int, l.split())) for l in b.split("\n")[1:]] for b in blocks[1:]]
def one(x):
    for m in maps:
        for d, s, n in m:
            if s <= x < s + n:
                x = d + x - s; break
    return x
print(min(map(one, seeds)))
rs = [(seeds[i], seeds[i] + seeds[i+1] - 1) for i in range(0, len(seeds), 2)]
for m in maps:
    out = []
    while rs:
        lo, hi = rs.pop()
        for d, s, n in m:
            a, b = max(lo, s), min(hi, s + n - 1)
            if a <= b:
                out.append((a - s + d, b - s + d))
                if lo < a: rs.append((lo, a - 1))
                if b < hi: rs.append((b + 1, hi))
                break
        else:
            out.append((lo, hi))
    rs = out
print(min(lo for lo, _ in rs))

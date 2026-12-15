import sys
g = [list(l) for l in sys.stdin.read().split() if l]
H, W = len(g), len(g[0])
sr, sc = next((r, c) for r in range(H) for c in range(W) if g[r][c] == "^")
D = [(-1, 0), (0, 1), (1, 0), (0, -1)]
def walk(block):
    r, c, d = sr, sc, 0
    seen = set(); states = set()
    while True:
        if (r, c, d) in states: return None
        states.add((r, c, d)); seen.add((r, c))
        r2, c2 = r + D[d][0], c + D[d][1]
        if not (0 <= r2 < H and 0 <= c2 < W): return seen
        if g[r2][c2] == "#" or (r2, c2) == block: d = (d + 1) % 4
        else: r, c = r2, c2
seen = walk(None)
print(len(seen))
print(sum(1 for p in seen if p != (sr, sc) and walk(p) is None))

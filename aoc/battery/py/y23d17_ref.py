import sys, heapq
g = [list(map(int, l)) for l in sys.stdin.read().split() if l]
H, W = len(g), len(g[0])
D = [(-1, 0), (1, 0), (0, -1), (0, 1)]
BACK = {0: 1, 1: 0, 2: 3, 3: 2}
def solve(lo, hi):
    start = (0, 0, 4, 0)
    dist = {start: 0}
    pq = [(0, start)]
    while pq:
        c, s = heapq.heappop(pq)
        if c > dist.get(s, 1 << 60): continue
        r, col, d, n = s
        if (r, col) == (H - 1, W - 1) and n >= lo: return c
        for e in range(4):
            if d != 4 and e == BACK[d]: continue
            if e == d:
                if n >= hi: continue
                n2 = n + 1
            else:
                if d != 4 and n < lo: continue
                n2 = 1
            r2, c2 = r + D[e][0], col + D[e][1]
            if not (0 <= r2 < H and 0 <= c2 < W): continue
            t = (r2, c2, e, n2); nc = c + g[r2][c2]
            if nc < dist.get(t, 1 << 60):
                dist[t] = nc; heapq.heappush(pq, (nc, t))
print(solve(1, 3)); print(solve(4, 10))

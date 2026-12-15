import sys
g = sys.stdin.read().split()
R, C = len(g), len(g[0])
conn = {"|": [(-1, 0), (1, 0)], "-": [(0, -1), (0, 1)], "L": [(-1, 0), (0, 1)],
        "J": [(-1, 0), (0, -1)], "7": [(1, 0), (0, -1)], "F": [(1, 0), (0, 1)]}
S = next((r, c) for r in range(R) for c in range(C) if g[r][c] == "S")
dirs = [d for d in [(-1, 0), (1, 0), (0, -1), (0, 1)]
        if 0 <= S[0] + d[0] < R and 0 <= S[1] + d[1] < C
        and (-d[0], -d[1]) in conn.get(g[S[0] + d[0]][S[1] + d[1]], [])]
loop, prev, cur = [S], S, (S[0] + dirs[0][0], S[1] + dirs[0][1])
while cur != S:
    loop.append(cur)
    nxt = [(cur[0] + dr, cur[1] + dc) for dr, dc in conn[g[cur[0]][cur[1]]] if (cur[0] + dr, cur[1] + dc) != prev][0]
    prev, cur = cur, nxt
print(len(loop) // 2)
n = len(loop)
area = abs(sum(loop[i][0] * loop[(i + 1) % n][1] - loop[(i + 1) % n][0] * loop[i][1] for i in range(n))) // 2
print(area - n // 2 + 1)

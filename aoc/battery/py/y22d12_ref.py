import sys
from collections import deque
g = sys.stdin.read().split()
R, C = len(g), len(g[0])
def h(ch): return ord({"S": "a", "E": "z"}.get(ch, ch))
S = next((r, c) for r in range(R) for c in range(C) if g[r][c] == "S")
E = next((r, c) for r in range(R) for c in range(C) if g[r][c] == "E")
def bfs(starts):
    dist = {s: 0 for s in starts}
    q = deque(starts)
    while q:
        r, c = q.popleft()
        if (r, c) == E: return dist[(r, c)]
        for nr, nc in ((r+1, c), (r-1, c), (r, c+1), (r, c-1)):
            if 0 <= nr < R and 0 <= nc < C and (nr, nc) not in dist and h(g[nr][nc]) <= h(g[r][c]) + 1:
                dist[(nr, nc)] = dist[(r, c)] + 1
                q.append((nr, nc))
    return -1
print(bfs([S]))
print(bfs([(r, c) for r in range(R) for c in range(C) if h(g[r][c]) == ord("a")]))

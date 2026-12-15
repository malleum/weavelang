import random, sys
random.seed(int(sys.argv[1]))
H, W = 34, 68
blob = {(H // 2, W // 2)}
def nbrs(i, j):
    return [(i + 1, j), (i - 1, j), (i, j + 1), (i, j - 1)]
while len(blob) < H * W * 0.35:
    i, j = random.choice(list(blob))
    n = random.choice(nbrs(i, j))
    if 0 <= n[0] < H and 0 <= n[1] < W:
        blob.add(n)
def inside(i, j):
    return (i, j) in blob
while True:
    # Fill holes: anything not reachable from outside the grid joins the blob.
    seen, stack = set(), [(-1, -1)]
    while stack:
        i, j = stack.pop()
        if (i, j) in seen or inside(i, j) or not (-1 <= i <= H and -1 <= j <= W):
            continue
        seen.add((i, j))
        stack += nbrs(i, j)
    holes = [(i, j) for i in range(H) for j in range(W) if not inside(i, j) and (i, j) not in seen]
    blob.update(holes)
    # A corner touched by two diagonal cells alone would be crossed twice.
    pinches = []
    for i in range(H + 1):
        for j in range(W + 1):
            a, b, c, d = inside(i - 1, j - 1), inside(i - 1, j), inside(i, j - 1), inside(i, j)
            if (a and d and not b and not c) or (b and c and not a and not d):
                pinches.append(random.choice([(i - 1, j), (i, j - 1)] if a else [(i - 1, j - 1), (i, j)]))
    pinches = [p for p in pinches if 0 <= p[0] < H and 0 <= p[1] < W]
    if not holes and not pinches:
        break
    blob.update(pinches)
R, C = 2 * H + 1, 2 * W + 1
links = {}
def link(a, b):
    links.setdefault(a, []).append(b)
    links.setdefault(b, []).append(a)
for i in range(H + 1):
    for j in range(W):
        if inside(i - 1, j) != inside(i, j):
            link((2 * i, 2 * j), (2 * i, 2 * j + 1)); link((2 * i, 2 * j + 1), (2 * i, 2 * j + 2))
for i in range(H):
    for j in range(W + 1):
        if inside(i, j - 1) != inside(i, j):
            link((2 * i, 2 * j), (2 * i + 1, 2 * j)); link((2 * i + 1, 2 * j), (2 * i + 2, 2 * j))
pipe = {frozenset([(-1, 0), (1, 0)]): "|", frozenset([(0, -1), (0, 1)]): "-", frozenset([(-1, 0), (0, 1)]): "L",
        frozenset([(-1, 0), (0, -1)]): "J", frozenset([(1, 0), (0, -1)]): "7", frozenset([(1, 0), (0, 1)]): "F"}
grid = [[random.choice("|-LJ7F...") for _ in range(C)] for _ in range(R)]
for (r, c), ns in links.items():
    assert len(ns) == 2
    grid[r][c] = pipe[frozenset((nr - r, nc - c) for nr, nc in ns)]
r, c = random.choice(list(links))
grid[r][c] = "S"
print("\n".join("".join(row) for row in grid))

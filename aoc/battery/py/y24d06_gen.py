import random, sys
# A lab with a long walk in it, which random obstacles never give: an
# outward spiral of turning points, then a scattering of obstacles off it.
random.seed(int(sys.argv[1]))
n = 130
g = [["." for _ in range(n)] for _ in range(n)]
D = [(-1, 0), (0, 1), (1, 0), (0, -1)]
r = c = n // 2
start = (r, c)
d, length, path = 0, 2, set()
while True:
    for _ in range(2):
        for _ in range(length):
            r, c = r + D[d][0], c + D[d][1]
            if not (0 <= r < n and 0 <= c < n): break
            path.add((r, c))
        else:
            orr, occ = r + D[d][0], c + D[d][1]
            if 0 <= orr < n and 0 <= occ < n:
                g[orr][occ] = "#"
            d = (d + 1) % 4
            continue
        break
    else:
        length += 3
        continue
    break
for _ in range(400):
    rr, cc = random.randrange(n), random.randrange(n)
    if (rr, cc) not in path and (rr, cc) != start:
        g[rr][cc] = "#"
g[start[0]][start[1]] = "^"
print("\n".join("".join(row) for row in g))

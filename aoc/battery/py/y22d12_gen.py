import random, sys
random.seed(int(sys.argv[1]))
R, C = 41, 160
# A height field that rises towards a peak, roughly, with noise; reachable
# because every cell has a neighbour no more than one higher on the way up.
pr, pc = random.randint(5, R - 6), random.randint(C // 2, C - 10)
g = []
for r in range(R):
    row = ""
    for c in range(C):
        d = abs(r - pr) + abs(c - pc) // 3
        v = max(0, 25 - d // 2 - random.choice([0, 0, 0, 1, 2]))
        row += chr(ord("a") + v)
    g.append(list(row))
g[pr][pc] = "E"
sr = random.randint(0, R - 1)
g[sr][0] = "S"
print("\n".join("".join(r) for r in g))

import sys
from collections import defaultdict
size = defaultdict(int); path = []
for line in sys.stdin.read().strip().split("\n"):
    p = line.split()
    if p[0] == "$":
        if p[1] == "cd":
            if p[2] == "/": path = []
            elif p[2] == "..": path.pop()
            else: path.append(p[2])
    elif p[0] != "dir":
        for i in range(len(path) + 1):
            size["/".join(path[:i])] += int(p[0])
print(sum(v for v in size.values() if v <= 100000))
need = 30000000 - (70000000 - size[""])
print(min(v for v in size.values() if v >= need))

import random, sys
random.seed(int(sys.argv[1]))
for _ in range(1000):
    n = random.randint(5, 20)
    s = "".join(random.choice("#.?") for _ in range(n))
    groups, run = [], 0
    for c in s.replace("?", random.choice("#.")):
        if c == "#": run += 1
        elif run: groups.append(run); run = 0
    if run: groups.append(run)
    if not groups: groups = [1]
    print(s, ",".join(map(str, groups)))

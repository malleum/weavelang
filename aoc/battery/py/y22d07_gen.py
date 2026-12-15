import random, sys
random.seed(int(sys.argv[1]))
out = ["$ cd /"]
def walk(depth):
    out.append("$ ls")
    subs = [f"d{random.randint(0, 999)}x{depth}{i}" for i in range(random.randint(0, 3 if depth < 6 else 0))]
    for s in subs: out.append(f"dir {s}")
    for i in range(random.randint(0, 5)):
        out.append(f"{random.randint(1000, 300000)} f{i}.txt")
    for s in subs:
        out.append(f"$ cd {s}"); walk(depth + 1); out.append("$ cd ..")
walk(0)
print("\n".join(out))

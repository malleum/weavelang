import random, sys, string
random.seed(int(sys.argv[1]))
names = set()
def fresh():
    while True:
        n = "".join(random.choice(string.ascii_lowercase) for _ in range(random.randint(2, 3)))
        if n not in names and n != "in":
            names.add(n)
            return n
flows = []
def make(name, depth):
    rules = []
    for _ in range(random.randint(1, 4)):
        to = random.choice("AR") if depth > 5 or random.random() < 0.35 else make(fresh(), depth + 1)
        rules.append(f"{random.choice('xmas')}{random.choice('<>')}{random.randint(1, 4000)}:{to}")
    default = random.choice("AR") if depth > 5 or random.random() < 0.5 else make(fresh(), depth + 1)
    flows.append(f"{name}{{{','.join(rules + [default])}}}")
    return name
make("in", 0)
random.shuffle(flows)
parts = ["{" + ",".join(f"{c}={random.randint(1, 4000)}" for c in "xmas") + "}" for _ in range(200)]
print("\n".join(flows) + "\n\n" + "\n".join(parts))

import random, sys, json
random.seed(int(sys.argv[1]))
def gen(d):
    if d > 4 or random.random() < 0.3:
        return random.randint(0, 10)
    return [gen(d + 1) for _ in range(random.randint(0, 5))]
out = []
for _ in range(150):
    a = [gen(1) for _ in range(random.randint(0, 5))]
    b = [gen(1) for _ in range(random.randint(0, 5))] if random.random() < .7 else json.loads(json.dumps(a))
    out.append(json.dumps(a).replace(" ", "") + "\n" + json.dumps(b).replace(" ", ""))
print("\n\n".join(out))

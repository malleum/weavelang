import random, sys
random.seed(int(sys.argv[1]))
for _ in range(850):
    xs = [random.randint(1, 999) for _ in range(random.randint(3, 9))]
    acc = xs[0]
    for x in xs[1:]:
        op = random.choice("+*|")
        acc = acc + x if op == "+" else acc * x if op == "*" else int(str(acc) + str(x))
    if acc > 10**14: continue
    if random.random() < 0.4: acc += random.randint(1, 50)
    print(f"{acc}: " + " ".join(map(str, xs)))

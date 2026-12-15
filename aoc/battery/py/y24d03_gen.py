import random, sys
random.seed(int(sys.argv[1]))
bits = ["mul(%d,%d)", "mul(%d,%d]", "mul[%d,%d)", "mul ( %d,%d)", "do()", "don't()", "do_not_mul(%d,%d)", "mul(%d,%d,%d)", "mul(1234,%d)"]
junk = "!@#$%^&*()_+-=[]{}<>?/,.:;'\"~` whatwhyhowfromselect"
lines = []
for _ in range(6):
    out = []
    while sum(map(len, out)) < 3000:
        if random.random() < 0.5:
            out.append("".join(random.choice(junk) for _ in range(random.randint(0, 6))))
        b = random.choice(bits)
        out.append(b.replace("%d", "{}").format(*[random.randint(0, 999) for _ in range(b.count("%d"))]))
    lines.append("".join(out))
print("\n".join(lines))

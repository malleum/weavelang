import sys, re, math
text = sys.stdin.read().split("\n\n")
instr = text[0].strip()
net = {a: (b, c) for a, b, c in re.findall(r"(\w+) = \((\w+), (\w+)\)", text[1])}
def steps(node, done):
    n = 0
    while not done(node):
        node = net[node][instr[n % len(instr)] == "R"]
        n += 1
    return n
print(steps("AAA", lambda x: x == "ZZZ") if "AAA" in net else 0)
print(math.lcm(*[steps(a, lambda x: x.endswith("Z")) for a in net if a.endswith("A")]))

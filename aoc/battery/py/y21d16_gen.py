import random, sys
random.seed(int(sys.argv[1]))
def lit(v):
    groups = []
    while True:
        groups.append(v & 15); v >>= 4
        if not v: break
    groups.reverse()
    return "".join(("1" if i < len(groups) - 1 else "0") + f"{g:04b}" for i, g in enumerate(groups))
def pkt(d):
    ver = f"{random.randint(0,7):03b}"
    if d > 4 or random.random() < 0.35:
        return ver + "100" + lit(random.randint(0, 2000))
    t = random.choice([0,1,2,3,5,6,7])
    k = 2 if t >= 5 else random.randint(1, 4)
    subs = [pkt(d + 1) for _ in range(k)]
    body = "".join(subs)
    if random.random() < 0.5:
        return ver + f"{t:03b}" + "0" + f"{len(body):015b}" + body
    return ver + f"{t:03b}" + "1" + f"{k:011b}" + body
b = pkt(0)
b += "0" * (-len(b) % 4)
print("".join(f"{int(b[i:i+4], 2):X}" for i in range(0, len(b), 4)))

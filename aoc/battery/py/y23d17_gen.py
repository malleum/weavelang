import random, sys
random.seed(int(sys.argv[1]))
n = 141
for _ in range(n): print("".join(random.choice("123456789") for _ in range(n)))

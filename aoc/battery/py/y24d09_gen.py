import random, sys
random.seed(int(sys.argv[1]))
n = 19999
print("".join(str(random.randint(1, 9)) if i % 2 == 0 else str(random.randint(0, 9)) for i in range(n)))

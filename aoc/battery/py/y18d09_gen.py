import random, sys
random.seed(int(sys.argv[1]) if len(sys.argv) > 1 else 0)
print("%d players; last marble is worth %d points" % (random.randint(9, 480), random.randint(25, 30000)))

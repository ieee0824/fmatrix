"""Check every 8-bit plan code on a singleton and compare against the charge bound."""
import check as c
import bounds
from random import Random


if __name__=='__main__':
    rng=Random(461)
    tested=0
    for code in range(256):
        tested += c.verify({(code*11+47)%128},[code],rng)
    for flags in range(4):
        w=bounds.charges(flags<<6)
        for _ in range(500):
            xs=set(rng.sample(range(128),rng.choice((1,2,5,10,17,32))))
            assert 2*c.estimate(xs,flags<<6)[0]<=sum(w[x] for x in xs)
    print('plan coverage',tested,'row/RHS checks, 2000 charge checks')

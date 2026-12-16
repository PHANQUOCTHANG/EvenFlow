import sys,collections
blocks={}
for line in open(sys.argv[1]):
    if line.startswith('mode'): continue
    loc,n,hit=line.rsplit(' ',2)
    n=int(n);hit=int(hit)
    if loc in blocks: blocks[loc]=(n,max(blocks[loc][1],hit))
    else: blocks[loc]=(n,hit)
c=collections.defaultdict(lambda:[0,0]); T=[0,0]
for loc,(n,hit) in blocks.items():
    pkg=loc.split(':')[0].rsplit('/',1)[0].split('/services/')[-1].split('/libs/')[-1]
    c[pkg][1]+=n; T[1]+=n
    if hit: c[pkg][0]+=n; T[0]+=n
for k,(a,b) in sorted(c.items(),key=lambda x:-(x[1][1]-x[1][0])): print(f'{k[-48:]:50} {a:5}/{b:5} {100*a/b:5.1f}%')
print(f'TOTAL {T[0]}/{T[1]} {100*T[0]/T[1]:.1f}%')

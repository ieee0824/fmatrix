"""Check 86-bit field format and stable order restoration. Python 3.10+."""
def pack(i,j):
    d=(j-i)&8191
    assert d
    if d>4096:i,j,d=j,i,8192-d
    return i|((d-1)<<13)

def unpack(code):
    i=code&8191
    return i,(i+1+(code>>13))&8191

def row(wide,narrow):
    a,b,c,d=wide
    x,y,z=narrow
    code=pack(a,b)|(pack(c,d)<<25)|(x<<50)|(y<<62)|(z<<74)
    assert code.bit_length()<=86
    return code

def read(code):
    q=(1<<25)-1
    return (*unpack(code&q),*unpack((code>>25)&q)),tuple((code>>k)&4095 for k in [50,62,74])

def main():
    for i in (0,1,1023,4096,8190,8191):
        for d in range(1,8192):
            j=(i+d)&8191
            assert set(unpack(pack(i,j)))=={i,j}
    for nmodes in (2,3,4):
        for n in (0,1,2,3,4,7,8,17,128,257):
            orig=[]
            modes=[]
            for k in range(n):
                # The fields denote two disjoint windows, tested independently here.
                orig.append(((k,8191-k,4096+k,4095-k),(0,4095,1+k)))
                modes.append((k*17+(k>>2)+3)%nmodes)
            ordered=sorted(range(n),key=modes.__getitem__)
            blob=b''.join((row(*orig[k])|(modes[i]<<86)).to_bytes(11,'little')
                          for i,k in enumerate(ordered))
            assert len(blob)==n*11
            got=[None]*n;pos=0
            for m in range(nmodes):
                for i in range(n):
                    if blob[i*11+10]>>6!=m:continue
                    code=int.from_bytes(blob[pos:pos+11],'little')
                    pos+=11
                    got[i]=read(code)
            assert pos==len(blob)
            for (a,b),(x,y) in zip(orig,got):
                assert sorted(a)==sorted(x) and b==y
    print('8191 directed differences, 6 base offsets, stable placement for 2/3/4 modes: OK')
if __name__=='__main__':main()

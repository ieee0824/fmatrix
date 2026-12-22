// Trusted fixtures only. All arithmetic on the guest uses explicit
// unsigned wrap. Two n-word rows suffice, even for very large k.
#include <stdint.h>
#include "uart.h"
typedef uint32_t u32;
typedef uint64_t u64;

static void word(u32 v) {
    for (unsigned i=0;i<4;i++) { send((char)(v&255)); v>>=8; }
}

static u64 wide(const u32 *p) { return p[0] | ((u64)p[1]<<32); }

static u32 verify(const u32 *r, const u32 *expected) {
    const u32 m=r[1], k=r[2], n=r[3], za=r[4], zb=r[5];
    const u32 *e=r+6, *f=e+4*za;
    u64 *prev=(u64 *)0x01000000;
    u64 *delta=prev+n;
    for (u32 j=0;j<n;++j) prev[j]=0;
    u32 pos=0;
    for (u32 i=0;i<m;++i) {
        u32 start=pos;
        u64 h=0, slope=0;
        while (pos<za && e[4*pos]==i) {
            h+=wide(e+4*pos+2)*(k-e[4*pos+1]);
            ++pos;
        }
        for (u32 j=0;j<n;++j) delta[j]=0;
        if (pos>start) {
            for (u32 p=0;p<zb;p++) {
                u32 t=f[4*p],j=f[4*p+1];
                if (t>=k || j>=n) return 0xffffffffu;
                while (start<pos && e[4*start+1]<t) {
                    u64 v=wide(e+4*start+2);
                    h-=v*(k-e[4*start+1]);
                    slope+=v;
                    ++start;
                }
                delta[j]+=(h+slope*(k-t))*wide(f+4*p+2);
            }
        }
        u64 prefix=0;
        for (u32 j=0;j<n;j++) {
            prefix+=delta[j];
            prev[j]+=prefix;
            if (prev[j]!=wide(expected+2*(i*n+j))) return i*n+j+1;
        }
    }
    return pos==za?0:0xfffffffeu;
}

void check(void) {
    init();
    const u32 *file=(const u32 *)0x02000000;
    if (file[0]!=0x31434d51 || file[1]>(32u<<20)) { word(0);return; }
    const u32 *p=file+3,*end=file+file[1]/4;
    word(file[0]);word(file[2]);
    for (u32 id=0;id<file[2];id++) {
        u32 size=p[0]/4,output=p[1]/4;
        const u32 *r=p+2;
        u32 m=r[1],k=r[2],n=r[3];
        if (r[0]!=0x31434d46 || !m || !k || !n || n>4096 || m>4096 ||
            size!=7+4*(r[4]+r[5]) || output!=2*m*n || r+size+output>end) {
            word(0);return;
        }
        u32 bad=verify(r,r+size);
        word(id+1);word(m);word(k);word(n);word(r[4]);word(r[5]);word(bad);
        if (bad) return;
        p=r+size+output;
    }
    word(p==end?0x314b4f51:0);
}

// Read trusted Go-generated FMS1 and test digit recovery on ARM1176.
// The host validates the records, including the CRC. No device I/O
// other than reporting the comparison through the QEMU serial line.
#include <stdint.h>
#include "uart.h"

typedef uint32_t u32;
typedef int32_t i32;
typedef int8_t i8;

static void word(u32 v) {
    for (unsigned i=0; i<4; ++i) { send((char)(v&255u)); v>>=8; }
}
static u32 bits(float f) {
    union {float f; u32 v;} u;
    u.f=f;
    return u.v;
}
static u32 verify(const u32 *record, const i8 *x, const u32 *expected) {
    u32 m=record[1], k=record[2], pitch=(k+15u)&~15u;
    const i8 *data=(const i8 *)(record+4);
    const u32 *scales=record+4+((m+7)>>3)*pitch;
    u32 t=0;
    for (u32 row=0;row<m;row+=8,data+=4*pitch) {
        float y[8];
        for (u32 i=0;i<8;i++) y[i]=0;
        for (u32 start=0;start<k;t++) {
            if (t>=record[3]) return 0xffffffffu;
            const u32 *s=scales+8*t;
            u32 code=0;
            for (u32 r=0;r<4;++r) code|=(s[r]>>31)<<r;
            u32 end=start+(16u<<code);
            if (end>k) end=k;
            for (u32 r=0;r<4;r++) {
                i32 high=0;
                u32 all=0;
                for (u32 j=start;j<end;j++) {
                    i32 p=data[(j>>2)*16+r*4+(j&3)];
                    // ARM uses arithmetic right shift for signed values.
                    high+=((p+8)>>4)*x[j];
                    all+=(u32)(p*x[j]);
                }
                i32 low=(i32)(all-((u32)high<<4));
                const float *scale=(const float *)s;
                y[r]+=(float)high*scale[r];
                y[4+r]+=(float)low*scale[r+4];
            }
            start=end;
        }
        for (u32 r=0;r<8 && row+r<m;++r)
            if (bits(y[r])!=expected[row+r]) return row+r+1;
    }
    return t==record[3]?0:0xfffffffeu;
}

void check(void) {
    init();
    const u32 *file=(const u32 *)0x02000000;
    if (file[0]!=0x31534d51 || file[1]>(32u<<20)) {word(0);return;}
    const u32 *p=file+3,*end=file+file[1]/4;
    word(file[0]);word(file[2]);
    for (u32 id=0;id<file[2];++id) {
        u32 size=p[0]/4, count=p[1];
        const u32 *rec=p+2;
        u32 m=rec[1],k=rec[2],b=rec[3];
        if (rec[0]!=0x31534d46 || !m || !k || !b || m>512 || k>(1u<<19) ||
            size!=5+((m+7)>>3)*((k+15u)&~15u)+8*b) {word(0);return;}
        p=rec+size;
        u32 bad=0;
        for (u32 q=0;q<count;q++) {
            const i8 *x=(const i8 *)p;
            p+=(k+3)>>2;
            if (!bad) bad=verify(rec,x,p);
            p+=m;
        }
        word(id+1);word(m);word(k);word(b);word(count);word(bad);
        if (bad) return;
    }
    word(p==end?0x314b4f51:0);
}

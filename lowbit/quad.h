// SDOT Vd.4S,Vn.16B,Vm.4B[lane]. Each lane now corresponds
// to one row rather than one quarter of a single row.
#define DOTLANE(d,n,m,i) WORD $(0x4f80e000 | ((m)<<16) | ((n)<<5) | (d) | (((i)&1)<<21) | (((i)&2)<<10))

#define LOAD_QUAD \
 VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]; \
 VLD1.P 16(R10),[V16.B16]

#define SHIFT_QUAD(op) \
 op $4,V8.B16,V12.B16; \
 op $4,V9.B16,V13.B16; \
 op $4,V10.B16,V14.B16; \
 op $4,V11.B16,V15.B16

#define DOT_QUAD(d,a,b,c,e) \
 DOTLANE(d,a,16,0); \
 DOTLANE(d,b,16,1); \
 DOTLANE(d,c,16,2); \
 DOTLANE(d,e,16,3)

#define PAIR_DOTS \
 DOT_QUAD(1,8,9,10,11); \
 DOT_QUAD(0,12,13,14,15)

#define FINISH_QUAD \
 VSHL $4,V0.S4,V2.S4; \
 VSUB V2.S4,V1.S4,V1.S4

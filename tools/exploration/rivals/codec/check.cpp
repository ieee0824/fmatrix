// c++ -O2 -std=c++17 check.cpp -o check && ./check
// Independent ordinal decoder. No external input and no B-table assumptions
// beyond the index layout in internal/indexpanel/window.go.
#include <array>
#include <cassert>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
using U = uint64_t;
using V = std::array<unsigned,8>;
constexpr unsigned L[4] = {0,12,26,38};
constexpr unsigned PO[4] = {0,12,10,6};
constexpr unsigned DO[4] = {8,4,2,14};
constexpr U spread(unsigned x) {
  return (U(x)<<L[0])|(U(x)<<L[1])|(U(x)<<L[2])|(U(x)<<L[3]);
}
constexpr U K = 1+(U(1)<<16)+(U(1)<<32);
constexpr unsigned C(unsigned n, unsigned k) {
  if(n<k)return 0;
  unsigned v=1;
  for(unsigned i=1;i<=k;i++)v=v*(n+1-i)/i;
  return v;
}
unsigned rank8(const V& v) {
  unsigned r=0;
  for(unsigned i=0;i<8;i++)r+=C(v[i]+i,i+1);
  return r;
}
V unrank8(unsigned r,unsigned top) {
  V v{};
  for(int i=7;i>=0;i--) {
    while(C(top+i,i+1)>r)--top;
    r-=C(top+i,i+1);
    v[i]=top;
  }
  assert(!r);
  return v;
}
template<bool direct> struct Codec {
  static constexpr unsigned count=direct?497:166;
  U lut[count]{};
  bool seen[count]{};
  Codec() {
    constexpr unsigned regular = direct?495:165;
    for(unsigned r=0;r<count;r++) {
      V v{};
      unsigned b=r<regular;
      if(b) {
        v=unrank8(r,direct?4:3);
        assert(rank8(v)==r);
      } else if(direct && r==496) v[6]=v[7]=1;
      for(unsigned j=0;j<4;j++) {
        unsigned hi_u=4*v[2*j], hi_e=4*(v[2*j+1]-v[2*j]);
        lut[r]|=U((hi_u+b+(direct?j:2*j))+(hi_e<<(direct?7:8)))<<L[j];
      }
    }
  }
  uint32_t encode(unsigned start,unsigned b,const V& h) {
    V v{}; unsigned x=0;
    for(unsigned j=0;j<4;j++) {
      unsigned u=h[2*j]-2*j-b+(direct?j:0);
      unsigned e=h[2*j+1]-h[2*j]-1;
      if(direct)e+=1-unsigned(start+h[2*j]>=128);
      v[2*j]=u/4; v[2*j+1]=u/4+e/4;
      x|=(u&3)<<PO[j]; x|=(e&3)<<DO[j];
      assert(!j||v[2*j]>=v[2*j-1]);
      assert(v[2*j+1]<=(direct?4U:3U));
    }
    unsigned r=b?rank8(v):(direct?495+v[6]:165);
    if(!b) {
      for(unsigned i=0;i<6;i++)assert(!v[i]);
      assert(v[6]==v[7] && v[6]<=unsigned(direct));
    }
    assert(r<count);seen[r]=true;
    return start|(r<<7)|(x<<16);
  }
  U decode(uint32_t w) const {
    U t=U(w>>16)*K;
    U lo = direct ? ((t&spread(3))|((t&spread(0x300))>>1)) : (t&spread(0x303));
    U base=lut[(w>>7)&511]+(w&127)*spread(1);
    U v=base+lo;
    return direct?v:((v&spread(127))|((v&spread(0xf00))>>1));
  }
  void check(unsigned start,unsigned b,const V& h) {
    uint32_t w=encode(start,b,h);
    assert((w&127)==start);
    U packed=decode(w);
    for(unsigned j=0;j<4;j++) {
      unsigned want=((start+h[2*j])&127)+128*(h[2*j+1]-h[2*j]-1);
      unsigned got=((packed>>L[j])&2047)-(direct?128:0);
      assert(got==want && got<1920);
    }
  }
  int used()const {int t=0; for(bool f:seen)t+=f;return t;}
};
static Codec<true> fast;
static Codec<false> compact;
static unsigned long long tests;
static unsigned rows,flipped;
static bool full;
void check(V h) {
  ++rows;
  unsigned b=1,delta=0,zmask=0;
  for(unsigned p:h)zmask|=1U<<p;
  for(unsigned j=0;j<4;j++)if(h[2*j+1]-h[2*j]>15)b=0;
  if(!b) {
    ++flipped;
    for(unsigned p=23;zmask&(1U<<p);--p)++delta;
    unsigned n=0;
    for(unsigned p=0;p<24;p++)if(p<delta||(zmask&(1U<<(p-delta))))h[n++]=p;
    assert(n==8);
    unsigned recovered=0;
    for(unsigned p=0;p<24;p++)if(!(zmask&(1U<<p)))recovered|=1U<<(p+delta);
    for(unsigned p:h)recovered|=1U<<p;
    assert(recovered==0xffffffU);
  }
  unsigned count=full?128:1;
  for(unsigned q=0;q<count;q++) {
    unsigned start=((full?q:rows*73)-delta)&127;
    compact.check(start,b,h);fast.check(start,b,h);++tests;
  }
}
void gen(V &v,unsigned i,unsigned p) {
  if(i==8) {check(v);return;}
  for(;p<=16+i;p++) {v[i]=p;gen(v,i+1,p+1);}
}
int main(int argc,char**) {
  full=argc>1;
  for(U x=0;x<65536;x++) {
    U t=x*K, p=(t&spread(3))|((t&spread(0x300))>>1);
    for(unsigned j=0;j<4;j++) {
      assert(((p>>L[j])&3)==((x>>PO[j])&3));
      assert(((p>>(L[j]+7))&3)==((x>>DO[j])&3));
    }
  }
  V h{};gen(h,0,1);
  assert(rows==490314 && flipped==4);
  std::printf("rows=%u right_anchor=%u rotations_tested=%llu occupied_ranks=%d/%u,%d/%u\n",
              rows,flipped,tests,compact.used(),compact.count,fast.used(),fast.count);
}

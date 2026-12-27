// c++ -O3 -std=c++17 check.cpp -o check && ./check
// ./check all  enumerates all 128 rotations of all C(23,8) patterns.
// This checks the integer decoder and symbolic supports. No timing.
#include <array>
#include <cassert>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
using U = uint64_t;
using W = uint32_t;
struct Atom { unsigned origin; W bits; };
constexpr U lane(U x,U y,U z,U w,int a,int b,int c) {
  return x|(y<<a)|(z<<b)|(w<<c);
}
struct Seven {
  static constexpr int H=148,N=21*H+16;
  static constexpr int s[4]={0,13,38,52};
  static constexpr U field=lane(63,127,127,127,13,38,52);
  static constexpr U step=lane(H,H,H,H,13,38,52);
  static constexpr U bias=lane(3*H-20,0,H,2*H,13,38,52);
  static constexpr unsigned mask=4095;
  static Atom atom(unsigned id) {
    assert(id<N);
    unsigned i=id/H, d=id%H;
    if(d<128)return {7*i,d};
    assert(i>=3 && i<=20); // i=0,1,2 have no live extras
    unsigned y=d-128, origin=7*(i-3);
    if(y<15)return {origin,(y+1)<<3};
    if(y<18)return {origin,64U|((y-14)<<28)};
    return {origin,((y==18)?32U:96U)|(1U<<28)};
  }
  static W encode(unsigned x,W row) {
    unsigned j=x/7,t=x%7,p=(t>=3),k=j+p;
    W m=row<<t, mid=m>>(7*p), h=m&127, tail=m>>28;
    unsigned y;
    if(!p) {
      y=20+(m>>21);
      assert(y<52);
    } else if(tail==0) {
      assert(h && (h&7)==0);
      y=(h>>3)-1;
    } else if(t==6) {
      assert(h==64 && tail<=3);
      y=14+tail;
    } else {
      assert(t==5 && tail==1 && (h==32 || h==96));
      y=18+(h>>6);
    }
    assert(k<=18);
    return y|(((mid>>7)&127)<<6)|((mid&127)<<13)|
        (((mid>>14)&127)<<20)|(k<<27);
  }
  static U decode(W w) {
    return (((U(w)<<32)|w)&field)+((w>>27)*step+bias);
  }
};
struct Six {
  static constexpr int H=193,N=24*H+64;
  static constexpr int s[4]={0,14,37,51};
  static constexpr U field=lane(63,63,255,63,14,37,51);
  static constexpr U step=lane(H,H,H,H,14,37,51);
  static constexpr U bias=lane(H,2*H,1,3*H,14,37,51);
  static constexpr unsigned mask=8191;
  static Atom atom(unsigned id) {
    assert(id<N);
    unsigned i=id/H,d=id%H;
    if(d<64)return {6*i,d};
    assert(i<=21);
    d-=64;
    for(unsigned a=1;a<=5;++a) {
      unsigned tails=(1U<<(6-a))-1, heads=1U<<(a-1);
      if(d<heads*tails) {
        unsigned head=(2*(d/tails)+1)<<(6-a);
        return {6*i,head|((1+d%tails)<<24)};
      }
      d-=heads*tails;
    }
    std::abort();
  }
  static W encode(unsigned x,W row) {
    unsigned j=x/6,t=x%6;
    W m=row<<t,h=m&63,tail=m>>24;
    unsigned u=h-1;
    if(tail) {
      unsigned a=6-t;
      unsigned before=(a-1)*32-(1U<<(a-1))+1;
      u=63+before+(h>>(t+1))*((1U<<t)-1)+tail-1;
    }
    assert(u<192 && j<=21);
    return ((m>>6)&63)|(u<<6)|(((m>>12)&63)<<14)|
      (((m>>18)&63)<<20)|(j<<26);
  }
  static U decode(W w) {
    return (((U(w)<<31)|w)&field)+((w>>26)*step+bias);
  }
};
template<class Plan> struct Verifier {
  std::array<Atom,Plan::N> atoms{};
  std::array<bool,Plan::N> used{};
  void verify(unsigned x,W row) {
    W w=Plan::encode(x,row);
    U ids=Plan::decode(w);
    unsigned origin=(x/((Plan::H==148)?7:6))*((Plan::H==148)?7:6);
    W covered=0;
    for(unsigned t=0;t<4;t++) {
      unsigned id=(ids>>Plan::s[t])&Plan::mask;
      assert(id<Plan::N);
      if(!used[id]) {used[id]=true;atoms[id]=Plan::atom(id);}
      Atom a=atoms[id];
      // Compare actual linear positions before folding mod 128. An
      // empty mask has no relevant origin.
      if(!a.bits)continue;
      unsigned first=a.origin+__builtin_ctz(a.bits);
      unsigned last=a.origin+31-__builtin_clz(a.bits);
      assert(first>=x && last<x+24 && last<=150);
      assert(a.origin>=origin && a.origin-origin<=29);
      W v=a.bits<<(a.origin-origin);
      assert(!(v&covered));
      covered|=v;
    }
    assert(covered==(row<<(x-origin)));
  }
  void report() const {
    unsigned n=0,hi=0;
    for(unsigned i=0;i<Plan::N;i++)if(used[i]) {++n;hi=i;}
    std::printf("stride=%d slots=%d touched=%u max_id=%u\n",Plan::H,Plan::N,n,hi);
  }
};
static Verifier<Seven> seven;
static Verifier<Six> six;
static U cases,patterns;
static bool all;
static void gen(unsigned at,unsigned holes,W m) {
  if(holes) {
    for(unsigned i=at;i<=24-holes;i++)gen(i+1,holes-1,m|(1U<<i));
    return;
  }
  W row=0xffffffU^m;
  assert((row&1) && __builtin_popcount(row)==16);
  ++patterns;
  for(unsigned q=0;q<(all?128U:1U);q++) {
    unsigned x=all?q:(37*patterns)&127;
    seven.verify(x,row);six.verify(x,row);++cases;
  }
}
int main(int argc,char**) {
  all=argc>1;
  gen(1,8,0);
  assert(patterns==490314 && cases==patterns*(all?128:1));
  std::printf("patterns=%llu cases=%llu\n",(unsigned long long)patterns,(unsigned long long)cases);
  seven.report();six.report();
}

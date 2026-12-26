// clang++ -O2 -std=c++17 check_masks.cpp -o check_masks && ./check_masks
// Additional signatures, small-table address identities and packed byte tails.
#include <array>
#include <algorithm>
#include <cassert>
#include <cstdint>
#include <cstdio>
#include <vector>
using U=uint64_t;
using W=uint32_t;
unsigned pop(W x) {return __builtin_popcount(x);}
W mask(int n) {return W((U(1)<<n)-1);}
W encode_tight24(W m,unsigned x){
  W a=(m>>1)&mask(22),h=a>>21;
  return (a^(h?mask(22):0))|(x<<21);
}
W decode_tight24(W v){
  W y=v&mask(21),w=pop(y),h=(w<=8);
  assert(w==7||w==8||w==14||w==15);
  W a=y^(h?mask(22):0),b=1^(w&1);
  return (1|(a<<1)|(b<<23))<<(v>>21);
}
W encode_tight23(W m,unsigned x){
  W a=(m>>1)&mask(20),h=a>>19,b=m>>21,k=pop(b);
  W i=(k==1?__builtin_ctz(b):(k==2?__builtin_ctz(b^7):0));
  return (a^(h?mask(20):0))|((x*3+i)<<19);
}
W decode_tight23(W v){
  W y=v&mask(19),h=pop(y)<=8,a=y^(h?mask(20):0),k=15-pop(a);
  W u=v>>19,x=u/3,i=u%3;
  assert(k<=3&&x<5);
  W b=k==0?0:k==1?(1U<<i):k==2?(7U^(1U<<i)):7;
  return (1|(a<<1)|(b<<21))<<x;
}
void check_tight() {
  unsigned total=0;
  // Enumerate every set of eight holes strictly after the chosen anchor.
  for(W h=255;h<(1U<<23);){
    W row=mask(24)^(h<<1);
    for(unsigned x=0;x<5;x++){
      W c=encode_tight24(row,x),d=encode_tight23(row,x);
      assert(c<(1U<<24) && d<(1U<<23));
      assert(decode_tight24(c)==(row<<x));
      assert(decode_tight23(d)==(row<<x));
      total++;
    }
    W lo=h&-h,up=h+lo;
    h=up|(((up^h)>>2)/lo);
  }
  assert(total==2451570);
  std::printf("q=0 exact tight signatures: %u\n",total);
}
// Parity of an odd-width block changes on complementation and is
// used as its sign. In an even-width block, parity is in the rank.
void check_parity(){
  unsigned cases=0;
  for(int n=3;n<=12;n++)for(W u=0;u<(1U<<n);u++){
    W full=mask(n),p=pop(u)&1,low=u&mask(n-1);
    W ordinary=low|(p<<(n-1));
    W back=low|(((ordinary>>(n-1))^(pop(low)&1))<<(n-1));
    assert(back==u);
    W s=(n%2)?p:(u>>(n-1));
    W canon=u^(s?full:0),rank,canonical;
    if(n%2){
      rank=canon&mask(n-1);
      canonical=rank|((pop(rank)&1)<<(n-1));
    }else{
      rank=(canon&mask(n-2))|(p<<(n-2));
      W v=rank&mask(n-2);
      canonical=v|(((rank>>(n-2))^(pop(v)&1))<<(n-2));
    }
    assert(rank<(1U<<(n-1)) && (canonical^(s?full:0))==u);
    cases++;
  }
  std::printf("per-block parity and half-table signs: %u\n",cases);
}
void check_left(){
  unsigned count=0;
  for(int b:{22,23,24,25,26,27,28,30,31,32})for(int n=1;n<=65;n++){
    std::vector<uint8_t> p((n*b+7)/8);
    W val=0;
    for(int i=0;i<n;i++){
      val=mask(b)^(W(i)*184733U&mask(b));
      for(int j=0;j<b;j++) p[(i*b+j)/8]|=((val>>j)&1)<<((i*b+j)%8);
    }
    for(int i=0;i<n;i++){
      U v=0;
      int at=i*b/8;
      for(int j=0;j<5&&at+j<int(p.size());j++)v|=U(p[at+j])<<(8*j);
      W got=(v>>((i*b)%8))&mask(b);
      assert(got==(mask(b)^(W(i)*184733U&mask(b))));
    }
    count++;
  }
  std::printf("packed tail formats checked: %u\n",count);
}
int main(){check_tight();check_parity();check_left();}

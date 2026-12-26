// clang++ -std=c++17 -O2 check.cpp -o check && ./check
// Test groups by weight. No full scan of the 601,080,390-element domain.
#include <algorithm>
#include <cassert>
#include <cstdint>
#include <cstdio>
using U=uint64_t;
using W=uint32_t;
using B=uint8_t;
constexpr U C(int n,int k) {
  if(k<0 || k>n)return 0;
  U z=1;
  for(int i=1;i<=k;i++)z=z*(n-i+1)/i;
  return z;
}
constexpr int ones(W x){return __builtin_popcount(x);}
constexpr int pagecount(int n,int p){
  int r=0;for(int i=0;i<=n;i++)r+=(C(n,i)+p-1)/p;return r;
}
template<int H,int L> struct Table {
  static constexpr int WID=2*H,P=1<<L,N=1<<H;
  static constexpr int NP=pagecount(WID,P);
  static_assert(H*H>=P && NP<256);
  uint16_t start[H+1][H+1]{};
  uint16_t inv[H+1]{},choose[WID+1]{};
  B off[H+1]{},cnt[H+1]{},masks[N]{},first[WID+1]{},page[NP]{};
  Table(){
    int p=0;
    for(int a=0;a<=H;a++) {
      off[a]=p;
      for(int x=0;x<N;x++)if(ones(x)==a)masks[p++]=x;
      cnt[a]=p-off[a];
      inv[a]=(8192+cnt[a]-1)/cnt[a];
    }
    assert(p==N);
    p=0;
    for(int k=0;k<=WID;k++){
      choose[k]=C(WID,k);
      first[k]=p;
      int v=0,lo=std::max(0,k-H),hi=std::min(k,H);
      for(int a=lo;a<=hi;a++){
        start[a][k-a]=v;
        v+=cnt[a]*cnt[k-a];
      }
      assert(v==choose[k]);
      for(int t=0;t<v;t+=P){
        int a=lo;
        while(a<hi && start[a+1][k-a-1]<=t)++a;
        int end=P-1;
        if(a<hi)end=std::min(end,int(start[a+1][k-a-1])-1-t);
        assert(a+2>hi || start[a+2][k-a-2]>=t+P);
        page[p++]=(a<<L)|end;
      }
    }
    assert(p==NP);
  }
  W count(int k) const {return k<0||k>WID?0:choose[k];}
  W rank(W x,const B *inverse) const {
    W a=x&(N-1),b=x>>H;
    return start[ones(a)][ones(b)]+inverse[a]+cnt[ones(a)]*inverse[b];
  }
  W unrank(int k,W r) const {
    assert(r<count(k));
    unsigned f=page[first[k]+(r>>L)];
    unsigned a=(f>>L)+((r&(P-1))>(f&(P-1))),b=k-a;
    unsigned q=r-start[a][b],v=(q*inv[a])>>13,u=q-cnt[a]*v;
    assert(u<cnt[a] && v<cnt[b]);
    return masks[off[a]+u]|(W(masks[off[b]+v])<<H);
  }
  void init(B *inverse) const {
    for(int j=0;j<N;j++)inverse[masks[j]]=j-off[ones(masks[j])];
    for(int x=0;x<1<<WID;x++){
      W r=rank(x,inverse);
      assert(unrank(ones(x),r)==W(x));
    }
  }
};
static Table<6,5> t12;
static Table<5,4> t10;
static B inv6[64],inv5[32];
W pack28(W x){
  W a=x&65535,b=x>>16,h=a>>15,y=a^(h?65535:0);
  W r=t12.rank(b,inv6)+(h?t12.count(16-ones(y)):0);
  assert(r<1024);
  return y|(r<<15);
}
W unpack28(W v){
  W y=v&32767,r=v>>15;
  int w=ones(y),n0=t12.count(16-w);
  bool h=r>=W(n0);
  W b=t12.unrank(h?w:16-w,r-(h?n0:0));
  return (y^(h?65535:0))|(b<<16);
}
W pack32(W x){return (x&0x3fffff)|(t10.rank(x>>22,inv5)<<22);}
W unpack32(W v){
  W y=v&0x3fffff;
  return y|(t10.unrank(16-ones(y),v>>22)<<22);
}
// Compare all suffixes for each possible prefix weight. Prefix ordering
// cannot change the suffix codec. Also check every first 16-bit prefix
// in the 28-column plan for recovery of the complemented sign.
void check28(){
  int peak=0;
  U total=0;
  for(int w=0;w<=15;w++){
    int n=t12.count(16-w)+t12.count(w);
    total+=C(15,w)*n;peak=std::max(peak,n);
    W y=(1U<<w)-1;
    for(int r=0;r<n;r++){
      W id=y|(W(r)<<15);
      W x=unpack28(id);
      assert(ones(x)==16 && pack28(x)==id);
    }
  }
  for(W a=0;a<65536;a++){
    int k=16-ones(a);
    if(k>12)continue;
    W x=a|(((1U<<k)-1)<<16);
    assert(unpack28(pack28(x))==x);
  }
  assert(peak==1012 && total==C(28,16));
  std::printf("28: sets=%llu peak=%d pages=%d decoder=%zu\n",(unsigned long long)total,peak,t12.NP,sizeof(t12));
}
void check32(){
  U total=0;
  for(int w=0;w<=22;w++){
    unsigned n=t10.count(16-w);
    total+=C(22,w)*n;
    W y=(1U<<w)-1;
    for(W r=0;r<n;r++){
      W id=y|(r<<22),x=unpack32(id);
      assert(ones(x)==16 && pack32(x)==id);
    }
  }
  assert(total==C(32,16));
  std::printf("32: sets=%llu peak=252 pages=%d decoder=%zu\n",(unsigned long long)total,t10.NP,sizeof(t10));
}
void raw_prefix(int n,int budget) {
  int maxRaw=-1;
  for(int t=0;t<=budget;t++){
    U maxGroup=0;
    for(int w=0;w<=t;w++)maxGroup=std::max(maxGroup,C(n-t,16-w));
    if(maxGroup<=U(1)<<(budget-t))maxRaw=t;
  }
  std::printf("raw prefix: n=%d budget=%d max=%d\n",n,budget,maxRaw);
}
void signed_prefix() {
  int best=-1;
  for(int t=1;t<=26;t++){
    U peak=0;
    for(int w=0;w<t;w++)peak=std::max(peak,C(28-t,16-w)+C(28-t,16-t+w));
    if(peak<=(U(1)<<(26-t)))best=t;
  }
  assert(best==16);
  std::printf("signed prefix: n=28 budget=25 max=%d\n",best);
}
int main(){
  t12.init(inv6);t10.init(inv5);
  check28();check32();
  raw_prefix(28,25);raw_prefix(28,26);raw_prefix(32,30);
  signed_prefix();
}

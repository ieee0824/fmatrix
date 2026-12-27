// c++ -std=c++17 -O3 check_fixed.cpp -o check_fixed && ./check_fixed
// Compile with assertions enabled. An extra argument tests all rotations.
#include <cassert>
#include <cstdint>
#include <cstdio>
using U=uint64_t;
using W=uint32_t;
struct Nine {
  static constexpr int w=9,q=3,space=641,max=16*641+128,width=14;
  static constexpr int source[q]={0,19,10}, target[q]={0,19,42};
  static constexpr int top=28;
};
struct Five {
  static constexpr int w=5,q=5,space=49,max=29*49+32,width=11;
  static constexpr int source[q]={0,11,22,6,17}, target[q]={0,11,22,38,49};
  static constexpr int top=27;
};
template<class A> struct Test {
  static constexpr int q=A::q,w=A::w,h=A::space,k=24-(q-1)*w;
  U fields=0,step=0,bias=0;
  bool seen[A::max]{};
  Test() {
    for(int i=0;i<q;i++) {
      fields|=U((1<<(w+(i==0)))-1)<<A::target[i];
      step|=U(h)<<A::target[i];
      bias|=U(i?i*h:1)<<A::target[i];
    }
    assert(h==(1<<w)+(k-2)*(1<<(k-1))+1);
  }
  static W encode(int x,W support) {
    int j=x/w,t=x%w,a=w-t;
    W r=support<<t, head=r&((1<<w)-1),tail=r>>(q*w);
    W outer=head-1;
    if(tail) {
      assert(a<k);
      unsigned prefix=(a-1)*(1U<<(k-1))-(1U<<(a-1))+1;
      outer=(1U<<w)-1+prefix+(head>>(t+1))*((1U<<(k-a))-1)+(tail-1);
    }
    assert(outer<h-1);
    W code=outer|(W(j)<<A::top);
    for(int i=1;i<q;i++)code|=((r>>(i*w))&((1<<w)-1))<<A::source[i];
    return code;
  }
  static W outer_mask(unsigned d) {
    if(d<(1U<<w))return d;
    d-=1U<<w;
    for(unsigned a=1;a<k;a++) {
      unsigned nt=(1U<<(k-a))-1, count=nt<<(a-1);
      if(d<count)return ((2*(d/nt)+1)<<(w-a))|((d%nt+1)<<(q*w));
      d-=count;
    }
    assert(false);return 0;
  }
  void check(unsigned x,W support) {
    W code=encode(x,support);
    U ids=(((U(code)<<32)|code)&fields)+(code>>A::top)*step+bias;
    W row=0;
    for(int i=0;i<q;i++) {
      unsigned id=(ids>>A::target[i])&((1U<<A::width)-1);
      assert(id<A::max && id/h==x/w+i);
      seen[id]=true;
      unsigned d=id%h;
      assert(!i||d<(1U<<w));
      W pieces=i?d<<(i*w):outer_mask(d);
      assert(!(row&pieces));
      row|=pieces;
    }
    assert(row==(support<<(x%w)));
  }
  void report() const {
    unsigned n=0,hi=0;
    for(unsigned i=0;i<A::max;i++)if(seen[i]){++n;hi=i;}
    std::printf("width=%d stride=%d slots=%d touched=%u max_id=%u\n",w,h,A::max,n,hi);
  }
};
static Test<Nine> n;
static Test<Five> f;
static unsigned rows,total;
static bool all;
static void visit(unsigned at,unsigned holes,W r) {
  if(holes) {
    for(unsigned i=at;i<=24-holes;i++)visit(i+1,holes-1,r^(1U<<i));
    return;
  }
  rows++;
  for(unsigned p=0;p<(all?128U:1U);p++) {
    unsigned x=all?p:(53*rows)&127;
    n.check(x,r);f.check(x,r);total++;
  }
}
int main(int argc,char**) {
  all=argc>1;
  visit(1,8,0xffffff);
  assert(rows==490314 && total==rows*(all?128:1));
  std::printf("widths=9,5 rows=%u rotations_tested=%u\n",rows,total);
  n.report();f.report();
}

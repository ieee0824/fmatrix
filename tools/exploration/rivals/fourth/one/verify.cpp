// clang++ -O3 -std=c++17 verify.cpp -o verify
// ./verify 26 [maximum-nodes-per-cycle-type [cycle lengths ...]]
// e = 26,27,28. A zero node budget means no cutoff. Single-threaded.
#include <algorithm>
#include <cassert>
#include <cstdint>
#include <cstdlib>
#include <iostream>
#include <vector>
using namespace std;
using U = uint64_t;
constexpr int n=12, all=(1<<n)-1;
int bit(int i) { return 1<<i; }
int pc(int x) { return __builtin_popcount((unsigned)x); }
int first(int x) { return __builtin_ctz((unsigned)x); }
int f[n],pred[n],image[4096],adj[n];
int edge_count,required_marks,root_degree;
U node_budget,visited,leaves,passed,lo_branches,mark_branches,rest_branches;
bool capped;
vector<int> shape,groups[n][n],marked[n][n],residuals;
// At depth d, req[d][i] holds all mandatory neighbours of i, including
// the already fixed neighbours. If i is fixed then req is not consulted.
int req[13][n];
int pool[13][n][2048],lengths[13][n];
int low_target[4096];
int A(int i,int m) { return all & ~(bit(i)|bit(f[i])|m); }
bool hit_limit(){
 ++visited;
 if(node_budget && visited>node_budget)capped=true;
 return capped;
}
bool two_isolated(int i,int j,int D){
 int K=bit(i)|bit(j);
 if(pc(D&image[D|K])>=6)return true;
 int rem=all&~(D|K);
 if(pc(rem)!=4||pc(image[rem]&D)!=1)return false;
 int v=pred[first(image[rem]&D)];
 return (image[rem]&~D)==(K|bit(v));
}
bool side(int K,int N){
 int D=N&~K;
 if((D|K)==all)return true;
 int edges=pc(D&image[D]);
 return edges>=3||(edges==2&&(pc(K)+pc(D&image[K]))%2==0);
}
bool cuts(int u,int fixed){
 for(int a=fixed&adj[u];a;a&=a-1){
  int v=first(a),K=bit(u)|bit(v),N=adj[u]|adj[v];
  if(!side(K,N))return false;
  for(int b=fixed&N&~K;b;b&=b-1){
   int w=first(b),L=K|bit(w),P=N|adj[w];
   if(!side(L,P))return false;
   for(int c=fixed&P&~L;c;c&=c-1){
    int z=first(c);
    if(!side(L|bit(z),P|adj[z]))return false;
   }
  }
 }
 return true;
}
// A marked slot contains one prescribed missing pair. If v in A is
// also isolated, three singles would already force eight references.
bool valid_other(int h,int v,int mask){
 int av=A(h,adj[h]);
 if(!(av&bit(v)))return true;
 int rem=av&~(mask|bit(v));
 return 10*pc(rem)-9*pc(image[rem]&(bit(h)|bit(v)))<13;
}
bool force_at_mark(int h,int fixed,int* next){
 int av=A(h,adj[h]);
 for(int a=av;a;a&=a-1){
  int i=first(a);
  if((fixed&bit(i))&&!valid_other(h,i,adj[i]))return false;
  for(int b=av&~bit(i);b;b&=b-1){
   int j=first(b),pair=bit(i)|bit(j),K=pair|bit(h);
   // a^7 b^7, or a b c^6 d^6. With h^2 isolated, the two
   // remaining slots i and j must admit a pair in these cases.
   bool force=!(image[pair]&K);
   int spare=av&~pair;
   if(pc(spare)==2&&!(image[spare]&K))force=true;
   if(force){
    if((fixed&bit(i))&&!(adj[i]&bit(j)))return false;
    next[i]|=bit(j);
   }
  }
 }
 return true;
}
bool syntactic(int u,int m,int fixed,const int* now){
 return (m&now[u])==now[u] && !(m&fixed&~now[u]);
}
// The fixed set consists of complete adjacency rows. It is never
// necessary to inspect a stale adjacency outside this set.
bool put(int u,int m,int fixed,int selected,bool missing){
 int depth=pc(fixed);
 if(!syntactic(u,m,fixed,req[depth]))return false;
 adj[u]=m;
 for(int q=selected;q;q&=q-1)if(!valid_other(first(q),u,m))return false;
 for(int q=fixed&~m;q;q&=q-1){
  int v=first(q);
  if(!two_isolated(u,v,m|adj[v]))return false;
 }
 if(!cuts(u,fixed))return false;
 int* next=req[depth+1];
 copy(req[depth],req[depth]+n,next);
 for(int q=m;q;q&=q-1)next[first(q)]|=bit(u);
 if(missing&&!force_at_mark(u,fixed,next))return false;
 for(int q=fixed&~m;q;q&=q-1){
  int v=first(q);
  int common=all&~(bit(u)|bit(v)|m|adj[v]);
  for(int w=common;w;w&=w-1){
   int j=first(w);
   int K=bit(u)|bit(v)|bit(j);
   int extra=common&low_target[K];
   next[j]|=extra;
   if(fixed&bit(j)){
    if(extra&~adj[j])return false;
    int rem=common&~(bit(j)|adj[j]);
    if(10*pc(rem)-9*pc(image[rem]&K)>=13)return false;
   }
  }
 }
 return true;
}

// Residual state uses two 12-bit masks: occupied, doubled.
int count_pts(int x){return pc(x&all)+pc(x>>12);}
int take(int x,int i){return x^((x>>12&bit(i))?(bit(i)<<12):bit(i));}
bool match(int x,int singles,int blocked){
 if(count_pts(x)<=singles)return true;
 int occ=x&all,dups=x>>12;
 int u=0,best=100,opts=0;
 for(int b=occ;b;b&=b-1){
  int i=first(b);
  int choices=(occ&adj[i])|(dups&bit(i)&~blocked);
  if(pc(choices)<best){u=i;best=pc(choices);opts=choices;}
 }
 int rem=take(x,u);
 for(int q=opts;q;q&=q-1)if(match(take(rem,first(q)),singles,blocked))return true;
 return singles&&match(rem,singles-1,blocked);
}
bool match_necessary(int r,int selected){
 if(count_pts(r)==7)return match(r,1,0);
 int protect=(r>>12)&selected;
 if(!protect)return match(r,0,0);
 // A free size-six insertion at v is possible if f(v) is empty
 // and the predecessor of v does not have two points. Missing pairs
 // at v need not survive the removal of the two required triples.
 int valid=0;
 for(int z=all&~r;z;z&=z-1){
  int v=pred[first(z)];
  if(!((r>>12)&bit(pred[v])))valid|=bit(v);
 }
 assert(valid);
 if(valid&~protect)return match(r,0,protect);
 for(int b=valid;b;b&=b-1)
  if(!match(r,0,protect&~bit(first(b))))return false;
 return true;
}
void check(int selected){
 ++leaves;
 for(int j=0;j<(int)residuals.size();j++){
  if(!match_necessary(residuals[j],selected)){
   if(j)swap(residuals[j],residuals[j/2]);
   return;
  }
 }
 ++passed;
 cout<<"candidate";
 for(int a:shape)cout<<' '<<a;
 cout<<" marks "<<selected<<" adj";
 for(int m:adj)cout<<' '<<m;
 cout<<'\n'<<flush;
}

// Remaining rows have degree >=4. Their total excess over four is slack.
void finish(int fixed,int selected,int slack){
 if(hit_limit())return;
 ++rest_branches;
 if(fixed==all){if(!slack)check(selected);return;}
 int d=pc(fixed),u=-1,least=0,most=0,len=2049;
 for(int b=all^fixed;b;b&=b-1){
  int i=first(b),k=lengths[d][i];
  if(!k)return;
  least+=pc(pool[d][i][0])-4;
  most+=pc(pool[d][i][k-1])-4;
  if(k<len){u=i;len=k;}
 }
 if(least>slack||most<slack)return;
 int lower=pc(pool[d][u][0]);
 for(int k=0;k<len&&!capped;k++){
  int m=pool[d][u][k];
  if(least-lower+pc(m)>slack)break;
  if(!put(u,m,fixed,selected,false))continue;
  int new_fixed=fixed|bit(u),new_slack=slack-pc(m)+4;
  bool good=true;
  for(int b=all^new_fixed;b;b&=b-1){
   int i=first(b),z=0,old_low=pc(pool[d][i][0]);
   for(int t=0;t<lengths[d][i];t++){
    int g=pool[d][i][t];
    if(least-lower-old_low+pc(m)+pc(g)>slack)break;
    if(!syntactic(i,g,new_fixed,req[d+1]))continue;
    if(m&bit(i)){
     if(!side(bit(u)|bit(i),m|g))continue;
    }else if(!two_isolated(u,i,m|g))continue;
    pool[d+1][i][z++]=g;
   }
   if(!(lengths[d+1][i]=z)){good=false;break;}
  }
  if(good)finish(new_fixed,selected,new_slack);
 }
}
void start_regular(int fixed,int selected,int slack){
 int d=pc(fixed),minsum=0;
 for(int q=all^fixed;q;q&=q-1){
  int i=first(q),k=0;
  for(int a=max(4,pc(req[d][i]));a<=min(11,4+slack-minsum);a++){
   for(int m:groups[i][a]){
    if(!syntactic(i,m,fixed,req[d]))continue;
    if(!put(i,m,fixed,selected,false))continue;
    pool[d][i][k++]=m;
   }
  }
  if(!k)return;
  lengths[d][i]=k;
  minsum+=pc(pool[d][i][0])-4;
 }
 finish(fixed,selected,slack);
}
// The degree-three set is chosen in increasing slot order. Each
// previous low row frees one unit of excess degree for the other rows.
void lows(int fixed,int selected,int slack,int low_count,int next){
 if(hit_limit())return;
 ++lo_branches;
 // No low vertex at e=26 costs at least 11978. At e=27 or 28 the
 // marked rows already consume more than the available degree slack.
 if(low_count&&slack>=0)start_regular(fixed,selected,slack);
 if(low_count==4||slack+(4-low_count)<0)return;
 int eligible=0,d=pc(fixed);
 for(int i=next;i<n;i++)if(!(fixed&bit(i))&&pc(req[d][i])<=3)eligible|=bit(i);
 for(int b=eligible;b&&!capped;b&=b-1){
  if(slack+pc(b)<0)return;
  int i=first(b);
  for(int m:groups[i][3])if(put(i,m,fixed,selected,false))
    lows(fixed|bit(i),selected,slack+1,low_count+1,i+1);
 }
}
// Canonicalise only the first marked slot. Rotate other cycles independently
// and sort those of equal length by their neighbourhood masks.
bool canonical(int root,int m){
 int i=0,last[13]={};
 for(int len:shape){
  if(root<i||root>=i+len){
   int val=(m>>i)&(bit(len)-1),r=val;
   for(int h=1;h<len;h++){
    r=(r>>1)|((r&1)<<(len-1));
    if(r<val)return false;
   }
   if(last[len]>val)return false;
   last[len]=val;
  }
  i+=len;
 }
 return true;
}
void marks(int fixed,int next,int slack){
 if(hit_limit())return;
 ++mark_branches;
 int need=required_marks-pc(fixed);
 if(need==0){lows(fixed,fixed,slack,0,0);return;}
 int maxdeg=min(11,4+(slack+4)-(need-1)*(root_degree-4));
 int rest=all&~fixed&~(bit(next)-1);
 for(int b=rest;b&&!capped;b&=b-1){
  if(pc(b)<need)break;
  int i=first(b);
  for(int d=root_degree;d<=maxdeg;d++){
   for(int m:marked[i][d]){
    if(!put(i,m,fixed,fixed,true))continue;
    marks(fixed|bit(i),i+1,slack-(d-4));
   }
  }
 }
}
void search(){
 int i=0,prev=0;
 for(int len:shape){
  if(prev!=len){
   for(int d=6;d<=4+(2*edge_count-44)/required_marks;d++){
    root_degree=d;
    for(int m:marked[i][d])if(canonical(i,m)&&put(i,m,0,0,true))
     marks(bit(i),0,2*edge_count-48-(d-4));
   }
  }
  prev=len;i+=len;
 }
}
void run(){
 int start=0;
 for(int len:shape){
  for(int k=0;k<len;k++){
   int u=start+k;f[u]=start+((k+1)%len);pred[f[u]]=u;
  }
  start+=len;
 }
 image[0]=0;
 for(int m=1;m<=all;m++)image[m]=image[m&(m-1)]|bit(f[first(m)]);
 for(int K=0;K<=all;K++)if(pc(K)==3){
  low_target[K]=0;
  for(int b=all^K;b;b&=b-1){
   int j=first(b),Q=K|bit(j);
   if(pc(Q&image[Q])<=2)low_target[K]|=bit(j);
  }
 }
 for(int u=0;u<n;u++)for(int d=3;d<=11;d++){
  groups[u][d].clear();marked[u][d].clear();
  for(int m=0;m<=all;m++){
   if((m&bit(u))||pc(m)!=d||pc(m&image[m|bit(u)])<3)continue;
   groups[u][d].push_back(m);
   int rem=A(u,m);
   if(d>=6&&pc(rem)+pc(image[rem]&m)<=4)marked[u][d].push_back(m);
  }
 }
 residuals.clear();
 for(int occ=1;occ<=all;occ++){
  int avail=0;
  for(int q=occ;q;q&=q-1){
   int i=first(q);
   if(!(occ&bit(f[i])))avail|=bit(i);
  }
  for(int j=avail;;j=(j-1)&avail){
   if(pc(occ)+pc(j)==10||(pc(occ)==5&&pc(j)==2))residuals.push_back(occ|(j<<12));
   if(!j)break;
  }
 }
 visited=leaves=passed=lo_branches=mark_branches=rest_branches=0;
 capped=false;
 search();
 cerr<<"cycles";
 for(int v:shape)cerr<<' '<<v;
 cerr<<" visits "<<visited<<" marks "<<mark_branches<<" low "<<lo_branches
     <<" regular "<<rest_branches<<" leaves "<<leaves<<" survivors "<<passed
     <<(capped?" capped":" complete")<<'\n';
}
void parts(int count,int hi){
 if(!count){run();return;}
 for(int len=min(count,hi);len>=2;len--){
  shape.push_back(len);parts(count-len,len);shape.pop_back();
 }
}
int main(int argc,char** argv){
 edge_count=argc>1?atoi(argv[1]):26;
 assert(26<=edge_count&&edge_count<=28);
 required_marks=2*edge_count-50;
 node_budget=argc>2?strtoull(argv[2],nullptr,10):0;
 if(argc>3){
  int s=0;
  for(int i=3;i<argc;i++){int v=atoi(argv[i]);assert(v>=2);s+=v;shape.push_back(v);}
  assert(s==12);run();
 }else parts(12,12);
 return 0;
}

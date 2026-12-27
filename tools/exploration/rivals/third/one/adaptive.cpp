// clang++ -O3 -std=c++17 adaptive.cpp -o adaptive
// ./adaptive 11 25 100000000  (max degree; max edges; nodes per cycle type)
#include <algorithm>
#include <array>
#include <cassert>
#include <cstdlib>
#include <cstdint>
#include <iostream>
#include <unordered_map>
#include <vector>
using namespace std;
using Counts = uint64_t;
constexpr int all=(1<<12)-1;
int pop(int v){return __builtin_popcount((unsigned)v);}
int low(int v){return __builtin_ctz((unsigned)v);}
int bit(int i){return 1<<i;}
int next_slot[12],before_slot[12],perm[4096],adj[12],degmax,edgecap;
int best=99999,nodes,complete,nodelimit,localbest;
bool stop_search;
vector<int> cases,flex;
vector<int> cycle;
int clen[12];
Counts triples[24];
long long ten_pass,cheap,adaptive_pass,extension_count,optional_count;
int two(int a,int b){return a | (b<<12);}
int countpts(int state){return pop(state&all)+pop(state>>12);}
int drop(int state,int i){return state^((state>>12&bit(i))?bit(i)<<12:bit(i));}

// Check exact matchability of r_i indistinguishable vertices.
// r_i=2 -> two occupied copies, a same-slot pair is always allowed.
bool cover(int state,int free_singles){
 if(countpts(state)<=free_singles)return true;
 int occ=state&all,doubles=state>>12;
 int mincnt=100,i0=0,opts=0;
 for(int p=occ;p;p&=p-1){
  int i=low(p);
  int q=(occ&adj[i])|(doubles&bit(i));
  if(pop(q)<mincnt){mincnt=pop(q);opts=q;i0=i;if(!q)break;}
 }
 int rem=drop(state,i0);
 for(int p=opts;p;p&=p-1) if(cover(drop(rem,low(p)),free_singles))return true;
 return free_singles && cover(rem,free_singles-1);
}
void init_cases(){
 cases.clear();flex.clear();
 for(int i=0;i<12;++i){
  before_slot[next_slot[i]]=i;
  Counts one=Counts(1)<<(4*i);
  triples[i]=3*one;
  triples[12+i]=2*one+(Counts(1)<<(4*next_slot[i]));
 }
 for(int d=10;d>=4;d-=3)
  for(int x=1;x<=all;x++)if(pop(x)<=d && 2*pop(x)>=d){
   int eligible=0;
   for(int j=x;j;j&=j-1){int i=low(j);if(!(x&bit(next_slot[i])))eligible|=bit(i);}
   for(int y=eligible;;y=(y-1)&eligible){
    if(pop(x)+pop(y)==d){
     if(d==10||(d==7&&pop(y)==2))cases.push_back(two(x,y));
     else if(d==7||(d==4&&!y))flex.push_back(two(x,y));
    }
    if(!y)break;
   }
  }
}
bool verify(){
 ++complete;
 for(int i=0;i<(int)cases.size();++i){
  int state=cases[i];
  if(!cover(state,(10-countpts(state))/3)){
   if(i>0)swap(cases[i],cases[i/2]);
   return false;
  }
 }
 return true;
}
// For independent i,j, D is their combined neighbourhood and A the
// common non-neighbours. A failure of the strong |D intersect f(D+K)|
// bound is possible only for a specific four-slot A, with v of width 10.
// Return -1 if impossible, 0 if unrestricted, or the forced width-10 bit.
int joint(int K,int D){
 if(pop(D&perm[D|K])>=6)return 0;
 int A=all&~(D|K);
 if(pop(A)!=4||pop(perm[A]&D)!=1)return -1;
 int v=bit(before_slot[low(perm[A]&D)]);
 if((perm[A]&~D)!=(K|v))return -1;
 return v;
}
bool compatible(int i,int cand,int fixed){
 for(int x=fixed&~cand;x;x&=x-1){
  int j=low(x),cut=cand|adj[j];
  if(joint(bit(i)|bit(j),cut)<0)return false;
 }
 return true;
}

// Exact cover of an actual 16-point row. Counts are four-bit digits;
// no field ever exceeds 14 during the construction of a row.
int num(Counts x,int i){return int(x>>(4*i))&15;}
Counts unit(int i){return Counts(1)<<(4*i);}
unordered_map<Counts,bool> cache;
bool solve(Counts x,int n,int budget){
 if(!n)return true;
 if(n>3*budget)return false;
 if(n<=budget)return true;
 Counts key=x|(Counts(budget)<<48);
 auto hit=cache.find(key);
 if(hit!=cache.end())return hit->second;
 int i=__builtin_ctzll(x)/4,y=num(x,i),j=next_slot[i],h=before_slot[i];
 bool ok=false;
 if(y>=3)ok=solve(x-triples[i],n-3,budget-1);
 if(!ok&&y>=2&&num(x,j))ok=solve(x-triples[i+12],n-3,budget-1);
 if(!ok&&num(x,h)>=2)ok=solve(x-triples[h+12],n-3,budget-1);
 if(!ok&&y>=2)ok=solve(x-2*unit(i),n-2,budget-1);
 for(int b=adj[i];b&&!ok;b&=b-1){
  int t=low(b);
  if(num(x,t))ok=solve(x-unit(i)-unit(t),n-2,budget-1);
 }
 if(!ok)ok=solve(x-unit(i),n-1,budget-1);
 if(cache.size()<500000)cache.emplace(key,ok);
 return ok;
}
int must_narrow,cost,mask;
bool choose_widths(){
 if(pop(must_narrow)>4)return false;
 cost=99999;mask=0;
 for(int m=0;m<=all;++m)if(pop(m)==4&&(m&must_narrow)==must_narrow){
  int w=620+128+8400+10*pop(m&perm[m]);
  for(int i=0;i<12;i++)for(int j=i+1;j<12;j++)if(adj[i]&bit(j))w+=(11-(m>>i&1))*(11-(m>>j&1));
  if(w<cost){cost=w;mask=m;}
 }
 return cost<=11977;
}
bool check_extension(Counts x){
 int narrow=0;
 for(int i=0;i<12;i++){
  int a=num(x,i);
  if(a>11)return true;
  if(a==11)narrow|=bit(i);
 }
 if(narrow&must_narrow)return true;
 ++extension_count;
 if(solve(x,16,7))return true;
 if(!narrow)return false;
 // There can be at most one count-11 slot in a 16-point row.
 must_narrow|=narrow;
 return choose_widths();
}
bool extend(Counts x,int count,int start){
 if(!count)return check_extension(x);
 for(int i=start;i<24;i++)if(!extend(x+triples[i],count-1,i))return false;
 return true;
}
bool adaptive(int r){
 int d=countpts(r);
 Counts x=0;
 for(int i=0;i<12;i++)x+=unit(i)*(((r>>i)&1)+((r>>(i+12))&1));
 // Probe the most concentrated choices before the exhaustive expansion.
 if(d==7){
  for(int i=0;i<12;++i)if(!check_extension(x+9*unit(i)))return false;
 }else{
  for(int i=0;i<12;i++)for(int j=i+1;j<12;j++)
   if(!check_extension(x+6*unit(i)+6*unit(j)))return false;
 }
 return extend(x,(16-d)/3,0);
}
void report(){
 ++ten_pass;
#ifdef PRINT_SURVIVORS
 cout<<"survivor";
 for(int z:adj)cout<<' '<<z;
 cout<<'\n';
#endif
 must_narrow=0;
 for(int i=0;i<12;i++)for(int j=i+1;j<12;j++)if(!(adj[i]&bit(j))){
  int need=joint(bit(i)|bit(j),adj[i]|adj[j]);
  if(need<0)return;
  must_narrow|=need;
 }
 // An omitted singleton is possible only in a slot with at most one
 // non-neighbour other than its predecessor. This diagnostic deliberately
 // overestimates the possible saving. It never prunes the main search.
 int optional=0;
 for(int i=0;i<12;++i)
  if(pop(all&~(adj[i]|bit(i)|bit(before_slot[i])))<=1)optional|=bit(i);
 if(optional){
  for(int m=0;m<=all;m++)if(pop(m)==4&&(m&must_narrow)==must_narrow){
   int w=9148+10*pop(m&perm[m])-11*pop(optional)+pop(optional&m);
   for(int i=0;i<12;i++)for(int j=i+1;j<12;j++)
    if(adj[i]&bit(j))w+=(11-(m>>i&1))*(11-(m>>j&1));
   if(w<11977){++optional_count;break;}
  }
 }
 if(!choose_widths())return;
 ++cheap;
 cache.clear();
 for(int i=0;i<(int)flex.size();++i){
  int r=flex[i];
  if(!cover(r,(10-countpts(r))/3)&&!adaptive(r)){
   if(i>0)swap(flex[i],flex[i/2]);
   return;
  }
 }
 ++adaptive_pass;
 localbest=min(localbest,cost);
 if(cost<best){
  cout<<"GOOD cost "<<cost<<" width10mask "<<mask<<" cycles ";
  for(int v:cycle)cout<<v<<',';
  cout<<" adj ";for(int z:adj)cout<<z<<',';
  cout<<"\n"<<flush;
  best=cost;
 }
 if(best<11977)stop_search=true;
}
// After choosing a minimum degree root among slots in cycles of its own
// length, the other cycles may still be rotated and permuted freely.
bool canonical(int root,int cand){
 int start=0,previous[13]={};
 for(int h:cycle){
  if(root<start||root>=start+h){
   int val=(cand>>start)&(bit(h)-1);
   int r=val;
   for(int j=1;j<h;j++){
    r=(r>>1)|((r&1)<<(h-1));
    if(r<val)return false;
   }
   if(val<previous[h])return false;
   previous[h]=val;
  }
  start+=h;
 }
 return true;
}
int st[13][12][2048],nopt[13][12];
// A side K of a vertex separator can retain |K|+|f(K) intersect D| points.
// If both sides can retain odd counts adding to ten, they cannot be paired.
bool good_boundary(int K,int hood){
 int D=hood&~K;
 if((K|D)==all)return true;
 int t=pop(D&perm[D]);
 return t>=3 || (t==2 && (pop(K)+pop(D&perm[K]))%2==0);
}
bool local_cuts(int u,int fixed){
 for(int p=fixed&adj[u];p;p&=p-1){
  int j=low(p),K=bit(u)|bit(j),hood=adj[u]|adj[j];
  if(!good_boundary(K,hood))return false;
  for(int q=fixed&hood&~K;q;q&=q-1){
   int k=low(q),L=K|bit(k),N=hood|adj[k];
   if(!good_boundary(L,N))return false;
   for(int z=fixed&N&~L;z;z&=z-1){
    int l=low(z);
    if(!good_boundary(L|bit(l),N|adj[l]))return false;
   }
  }
 }
 return true;
}
void descend(int depth,int fixed,int sum){
 if(++nodes>nodelimit||stop_search)return;
 if(depth==12){if(verify())report();return;}
 int u=0,nmin=10000,least=sum;
 for(int b=all^fixed;b;b&=b-1){
  int i=low(b);
  if(!nopt[depth][i])return;
  least+=pop(st[depth][i][0]);
  if(nopt[depth][i]<nmin){u=i;nmin=nopt[depth][i];}
 }
 if(least>2*edgecap)return;
 for(int k=0;k<nmin;k++){
  if(nodes>nodelimit||stop_search)return;
  int cand=st[depth][u][k];
  if(depth==0&&!canonical(u,cand))continue;
  if(least-pop(st[depth][u][0])+pop(cand)>2*edgecap)break;
  adj[u]=cand;
  if(!local_cuts(u,fixed))continue;
  int fixed2=fixed|bit(u);
  // Four independent slots with two outward arcs fail on 7,7,1,1.
  // Retain all four-sets whose induced permutation has >=3 arcs.
  int req[12]={};
  bool feasible=true;
  for(int h=fixed&~cand;h;h&=h-1){
   int j=low(h);
   int common=all&~(cand|adj[j]|bit(u)|bit(j));
   for(int t=common;t;t&=t-1){
    int v=low(t);
    int K=bit(u)|bit(j)|bit(v);
    for(int q=common^bit(v);q;q&=q-1){
     int w=low(q),Q=K|bit(w);
     if(pop(Q&perm[Q])<=2)req[v]|=bit(w);
    }
    if(fixed&bit(v)){
     if(req[v]&~adj[v])feasible=false;
     // Any 13 more points away from K and its pair-neighbours,
     // with each predecessor of K used at most once, force 3 singles.
     int A=common&~(bit(v)|adj[v]);
     if(10*pop(A)-9*pop(perm[A]&K)>=13)feasible=false;
    }
   }
  }
  if(!feasible)continue;
  bool ok=true;
  for(int b=all^fixed2;b;b&=b-1){
   int i=low(b),len=0;
   for(int j=0;j<nopt[depth][i];j++){
    int opt=st[depth][i][j];
    if(least-pop(st[depth][u][0])-pop(st[depth][i][0])+pop(cand)+pop(opt)>2*edgecap)break;
    if(depth==0&&clen[u]==clen[i]&&pop(opt)<pop(cand))continue;
    if(req[i]&~opt)continue;
    if(bool(opt&bit(u))!=bool(cand&bit(i)))continue;
    if(!(opt&bit(u)) && !compatible(i,opt,bit(u)))continue;
    st[depth+1][i][len++]=opt;
   }
   if(!len){ok=false;break;}
   nopt[depth+1][i]=len;
  }
  if(ok)descend(depth+1,fixed2,sum+pop(cand));
 }
}
void run_type(){
 int start=0;
 for(int p:cycle){
  for(int j=0;j<p;j++){next_slot[start+j]=start+(j+1)%p;clen[start+j]=p;}
  start+=p;
 }
 perm[0]=0;
 for(int m=1;m<=all;m++)perm[m]=perm[m&(m-1)]|bit(next_slot[low(m)]);
 init_cases();
 for(int i=0;i<12;i++){
  nopt[0][i]=0;
  for(int d=3;d<=degmax;d++)
   for(int m=0;m<=all;m++)if(!(m&bit(i)) && pop(m)==d && pop(m&perm[m|bit(i)])>=3)
    st[0][i][nopt[0][i]++]=m;
 }
 nodes=complete=0;localbest=99999;
 ten_pass=cheap=adaptive_pass=extension_count=optional_count=0;
 descend(0,0,0);
 cerr<<"cycles";
 for(int p:cycle)cerr<<' '<<p;
 cerr<<" visits "<<nodes<<" leaves "<<complete<<" forcedOK "<<ten_pass
     <<" within_budget "<<cheap<<" extensions "<<extension_count
     <<" optional "<<optional_count<<" valid "<<adaptive_pass<<" minimum "<<localbest
     <<(stop_search?" improved":nodes>nodelimit?" capped":" complete")<<"\n";
}
void parts(int n,int hi){
 if(stop_search)return;
 if(!n)run_type();
 for(int p=min(n,hi);p>=2;p--){
  cycle.push_back(p);
  parts(n-p,p);
  cycle.pop_back();
 }
}
void calibration(){
 for(int i=0;i<12;i++)next_slot[i]=i^1;
 init_cases();
 const int g[12]={0,2,1,1,3,3,4,4,5,5,6,6};
 for(int i=0;i<12;i++){
  adj[i]=0;
  for(int j=0;j<12;j++){
   int d=abs(g[i]-g[j]);
   if(i!=j&&(d<=1||d==6))adj[i]|=bit(j);
  }
 }
 assert(verify());
 for(int r:flex)assert(cover(r,(10-countpts(r))/3));
 int m=bit(0)|bit(4)|bit(6)|bit(8),p=620;
 for(int i=0;i<12;i++)for(int j=i+1;j<12;j++)
  if(adj[i]&bit(j))p+=(11-(m>>i&1))*(11-(m>>j&1));
 assert(p==3449);
 cerr<<"calibration P="<<p<<" T=8400 total="<<p+8528<<" rows "<<cases.size()+flex.size()<<"\n";
 cache.clear();
 Counts base=0;
 for(int i=0;i<8;++i)base+=2*unit(i);
 assert(solve(base,16,7));
 cache.clear();
 const int failed[12]={14,3201,3265,225,224,3096,3100,30,3584,3328,870,870};
 for(int i=0;i<12;i++){
  next_slot[i]=i<8?(i+1)%8:i^1;
  adj[i]=failed[i];
 }
 init_cases();
 assert(!solve(unit(0)+unit(5)+unit(6)+7*unit(8)+6*unit(9),16,7));
 cache.clear();
}
int main(int argc,char**argv){
 calibration();
 degmax=argc>1?atoi(argv[1]):11;
 edgecap=argc>2?atoi(argv[2]):25;
 nodelimit=argc>3?atoi(argv[3]):100000000;
 assert(degmax>=3&&degmax<=11);
 if(argc>4){
  int s=0;
  for(int i=4;i<argc;i++){cycle.push_back(atoi(argv[i]));s+=cycle.back();}
  assert(s==12);run_type();
 }else parts(12,12);
}

// Independent audit for the inherited hypotheses in INTERNAL.md.
// Checks all local maps by the 21 fixed-point-free permutation types.
#include <algorithm>
#include <array>
#include <cassert>
#include <iostream>
#include <vector>
using namespace std;
constexpr int n=12,V=4095;
using Row=array<int,n>;
int f[n],p[n],F[V+1];
long long types,widths,rows,insertions,isolations,cuts,joints,omissions;
long long low_profiles[n+1],marks_rejected,singles_rejected,swaps_rejected;
int bit(int i){return 1<<i;}
int size_of(int a){return __builtin_popcount(unsigned(a));}
int first(int a){assert(a);return __builtin_ctz(unsigned(a));}
int C2(int a){return a*(a-1)/2;}
int C3(int a){return a*(a-1)*(a-2)/6;}

void composition(int i,int left,Row& x){
 if(i<n-1){
  for(int a=0;a<=left;a++){x[i]=a;composition(i+1,left-a,x);}
  return;
 }
 x[i]=left;
 int T=0,P=0,B=0,k=0,J=0,L=0;
 for(int j=0;j<n;j++){
  int u=x[j],v=x[f[j]];
  T+=C3(10+u)+C2(10+u)*(10+v);
  P+=C2(10+u);
  B+=C2(u);J+=u*v;k+=!u&&!v;
  L+=C3(u)+C2(u)*v;
 }
 assert(T==8360+20*B+10*J+L&&T>=8400+10*k);
 assert(P==620+B);
 ++widths;
}

// Maximum number of disjoint allowed triples. Pairs and singles are
// granted freely among other points in all tests using this function.
int triples(Row& r){
 int best=0;
 for(int i=0;i<n;i++)if(r[i]>=2){
  r[i]-=2;
  for(int j:{i,f[i]})if(r[j]){
   r[j]--;best=max(best,1+triples(r));r[j]++;
  }
  r[i]+=2;
 }
 return best;
}
void check_insertions(const Row& r,bool every){
 int total=0,occ=0;
 for(int i=0;i<n;i++){
  assert(0<=r[i]&&r[i]<=2);
  assert(r[i]!=2||r[f[i]]==0);
  total+=r[i];
 }
 assert(total==10);
 for(int v=0;v<n;v++)if(!r[f[v]]&&r[p[v]]<=1){
  Row s=r;s[v]+=6;
  for(int j=0;j<n;j++){
   assert(!((s[j]>=2)&&s[f[j]]));
   assert(j==v||s[j]<3);
  }
  assert(s[v]>=6&&s[v]<=8);
  occ++;insertions++;
  if(!every)break;
 }
 assert(occ);
}
void remainders(){
 for(int occ=1;occ<=V;occ++){
  int avail=0;
  for(int i=0;i<n;i++)if((occ&bit(i))&&!(occ&bit(f[i])))avail|=bit(i);
  for(int d=avail;;d=(d-1)&avail){
   if(size_of(occ)+size_of(d)==10){
    Row r{};
    for(int i=0;i<n;i++)r[i]=bool(occ&bit(i))+bool(d&bit(i));
    check_insertions(r,true);
    rows++;
   }
   if(!d)break;
  }
 }
}
void choose_side(Row& r,int K,int D,int count){
 for(int i=0;i<n;i++)if(K&bit(i)){
  r[i]=min(count,1+int(bool(D&bit(f[i]))));
  count-=r[i];
 }
 assert(count==0);
}
void degree_and_cut(){
 for(int D=0;D<=V;D++){
  int outside=V^D;
  for(int a=outside;a;a&=a-1){
   int i=first(a);
   if(size_of(D&F[D|bit(i)])<3){
    Row r{};r[i]=1;
    choose_side(r,outside^bit(i),D,9);
    check_insertions(r,false);
    isolations++;
   }
   int choices=outside&~(bit(i)|bit(p[i]));
   if(size_of(choices)>=2){
    Row r{};
    r[i]=1;r[first(choices)]=8;r[first(choices&(choices-1))]=7;
    assert(!r[p[i]]&&r[i]==1);
    omissions++;
   }
  }
  int t=size_of(D&F[D]);
  if(t>2)continue;
  for(int K=outside;K;K=(K-1)&outside){
   int other=outside^K;
   if(!other)continue;
   if(t==2&&(size_of(K)+size_of(F[K]&D))%2==0)continue;
   int cap1=size_of(K)+size_of(F[K]&D);
   int cap2=size_of(other)+size_of(F[other]&D);
   int a=1;
   while(a<=9&&10-a>cap2)a+=2;
   assert(a<=9&&a<=cap1);
   Row r{};
   choose_side(r,K,D,a);choose_side(r,other,D,10-a);
   check_insertions(r,false);cuts++;
  }
 }
}
void independent_pair(){
 for(int i=0;i<n;i++)for(int j=i+1;j<n;j++){
  int K=bit(i)|bit(j),outside=V^K;
  for(int A=outside;A;A=(A-1)&outside){
   int D=outside^A,S=0;
   for(int q=A;q;q&=q-1)if(D&bit(f[first(q)]))S|=bit(first(q));
   if(size_of(A)+size_of(S)<=4)continue;
   if(size_of(A)==4&&size_of(S)==1&&F[A^S]==(K|S))continue;
   Row r{};
   r[i]=r[j]=1;
   if(size_of(A)>=5){
    int w=first(A&~(bit(p[i])|bit(p[j])));
    r[w]=10;
    int q=A^bit(w);
    for(int b=0;b<4;b++,q&=q-1)r[first(q)]=1;
   }else if(size_of(S)>=2){
    int a=first(S),b=first(S&(S-1));
    r[a]=8;r[b]=5;r[first(A&~(bit(a)|bit(b)))]=1;
   }else{
    int v=first(S);
    int w=first((A^S)&~(bit(p[i])|bit(p[j])|bit(p[v])));
    r[v]=2;r[w]=10;
    for(int t=A&~(bit(v)|bit(w));t;t&=t-1)r[first(t)]=1;
   }
   int total=0;
   for(int k=0;k<n;k++){assert(!r[k]||!(D&bit(k)));total+=r[k];}
   assert(total==16&&r[p[i]]<=1&&r[p[j]]<=1);
   assert(triples(r)<=3);
   joints++;
  }
 }
}
// Enumerate the entire degree-three subgraph without assuming any
// prior bound on its order, clique sizes, or closed neighbourhoods.
vector<int> possible[n],opposite;
int hood[n];
void profile(int L,int start){
 int ell=size_of(L),edges=0;
 for(int s=L;s;s&=s-1)edges+=size_of(L&hood[first(s)]);
 low_profiles[ell]++;
 if(ell==2&&edges){
  for(int U:opposite){assert((L&U)!=L);swaps_rejected++;}
 }
 for(int b=V^L;b;b&=b-1){
  int i=first(b),adjacent=0;
  for(int s=L;s;s&=s-1)if(hood[first(s)]&bit(i))adjacent|=s&-s;
  if(ell>=4||(ell==3&&!edges)){
   assert(size_of(L&~(adjacent|bit(p[i])))>=2);
   singles_rejected++;
  }
  if(ell>=5){
   int A=L&~(adjacent|bit(f[i]));
   bool violates=false;
   for(int x=A;x;x&=x-1)for(int y=x&(x-1);y;y&=y-1){
    int pair=(x&-x)|(y&-y);
    if(!(hood[first(x)]&(y&-y))&&!(F[pair]&(pair|bit(i))))violates=true;
   }
   assert(violates);
   marks_rejected++;
  }
 }
 for(int i=start;i<n;i++)for(int D:possible[i]){
  bool valid=true;
  for(int s=L;s;s&=s-1){
   int j=first(s);
   if(bool(D&bit(j))!=bool(hood[j]&bit(i)))valid=false;
   if(!(D&bit(j))&&size_of(D|hood[j])<6)valid=false;
  }
  if(!valid)continue;
  for(int part=L;part;part=(part-1)&L){
   int K=part|bit(i),boundary=D;
   for(int s=part;s;s&=s-1)boundary|=hood[first(s)];
   boundary&=~K;
   if((K|boundary)!=V&&size_of(boundary&F[boundary])<2){valid=false;break;}
  }
  if(valid){hood[i]=D;profile(L|bit(i),i+1);}
 }
}
void all_profiles(){
 opposite.clear();
 for(int U=0;U<=V;U++)if(F[U]==(V^U))opposite.push_back(U);
 for(int i=0;i<n;i++){
  possible[i].clear();
  for(int D=0;D<=V;D++)
   if(!(D&bit(i))&&size_of(D)==3&&!(D&~F[D|bit(i)]))possible[i].push_back(D);
 }
 profile(0,0);
}
void run(){
 ++types;
 for(int i=0;i<n;i++)p[f[i]]=i;
 for(int m=1;m<=V;m++)F[m]=F[m&(m-1)]|bit(f[first(m)]);
 Row x{};
 composition(0,8,x);remainders();degree_and_cut();independent_pair();all_profiles();
}
void split(int left,int cap){
 if(!left){run();return;}
 for(int s=2;s<=min(left,cap);s++){
  for(int i=0;i<s;i++)f[n-left+i]=n-left+((i+1)%s);
  split(left-s,s);
 }
}
int main(){
 split(n,n);
 assert(types==21&&widths==21*75582);
 cout<<"types "<<types<<" widths "<<widths<<" R10 "<<rows
     <<" insertions_including_witnesses "<<insertions<<" isolated "<<isolations
     <<" cuts "<<cuts<<" two_isolated "<<joints<<" singles "<<omissions<<endl;
 cout<<"degree_three_profiles";
 for(auto x:low_profiles)cout<<" "<<x;
 cout<<" no_mark "<<marks_rejected<<" no_single "<<singles_rejected
     <<" no_swap "<<swaps_rejected<<endl;
}

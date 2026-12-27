// 12-slot proof, checking only individual rows and pairs of rows.
// clang++ -O3 -std=c++17 pairs.cpp -o pairs && ./pairs
#include <algorithm>
#include <cassert>
#include <iostream>
#include <vector>
using namespace std;
constexpr int V=(1<<12)-1;
int count_bits(int m){return __builtin_popcount((unsigned)m);}
int bit(int i){return 1<<i;}
int F[V+1],pre[V+1];                      // image, inverse image
int e,q;
vector<int> cycles;
struct Row {
 int me,N,A,extra;                         // A=0 on unmarked rows
};
Row chosen[12];
vector<Row> low[12],marked[12],normal[12],marks_here[12],normal_here[12];
long long low_sets,mark_nodes,regular_nodes,graphs;

bool three_singles(const Row& a,const Row& b){
 if(!(a.A&b.me))return false;
 int C=a.A&~(b.me|b.N);
 return 10*count_bits(C)-9*count_bits(F[C]&(a.me|b.me))>=13;
}
bool compatible(const Row& a,const Row& b){
 bool adjacent=(a.N&b.me)!=0;
 if(adjacent!=bool(b.N&a.me))return false;
 int K=a.me|b.me, D=(a.N|b.N)&~K, R=V&~(K|D);
 if(adjacent){
  if(!R)return true;
  int h=count_bits(D&F[D]);
  return h>=3||(h==2&&count_bits(F[K]&D)%2==0);
 }
 int S=R&pre[D];
 if(count_bits(R)+count_bits(S)>4){
  if(count_bits(R)!=4||count_bits(S)!=1||F[R^S]!=(K|S))return false;
 }
 return !three_singles(a,b)&&!three_singles(b,a);
}
bool fits(const Row& a,int depth){
 for(int k=0;k<depth;k++)if(!compatible(a,chosen[k]))return false;
 return true;
}

// Among remaining unmarked rows, start with a shortest feasible list.
// Lists are in order of increasing excess over the base degree.
void regular(int depth,int unused,int spare){
 ++regular_nodes;
 if(!unused){graphs+=(spare==0);return;}
 int select=-1, shortest=2049, lower=0;
 for(int i=0;i<12;i++)if(unused&bit(i)){
  int length=0;
  for(auto a:normal_here[i]){
   if(a.extra>spare||length==shortest)break;
   if(!fits(a,depth))continue;
   if(!length)lower+=a.extra;
   ++length;
  }
  if(!length||lower>spare)return;
  if(length<shortest){select=i;shortest=length;}
 }
 for(auto a:normal_here[select]){
  if(a.extra>spare)break;
  if(!fits(a,depth))continue;
  chosen[depth]=a;
  regular(depth+1,unused^a.me,spare-a.extra);
 }
}
void marks(int depth,int unused,int spare,int left,int start){
 ++mark_nodes;
 if(!left){regular(depth,unused,spare);return;}
 for(int i=start;i<12;i++)if(unused&bit(i)){
  if(count_bits(unused>>i)<left)break;
  for(auto a:marks_here[i]){
   if(a.extra>spare)break;
   if(!fits(a,depth))continue;
   chosen[depth]=a;
   marks(depth+1,unused^a.me,spare-a.extra,left-1,i+1);
  }
 }
}
void prepare(int ell,int unused,int spare){
 ++low_sets;
 int places=0;
 for(int i=0;i<12;i++)if(unused&bit(i)){
  marks_here[i].clear();
  for(auto a:marked[i])if(a.extra<=spare&&fits(a,ell))marks_here[i].push_back(a);
  places+=!marks_here[i].empty();
 }
 if(places<q)return;
 for(int i=0;i<12;i++)if(unused&bit(i)){
  normal_here[i].clear();
  for(auto a:normal[i])if(a.extra<=spare&&fits(a,ell))normal_here[i].push_back(a);
  if(normal_here[i].empty()&&marks_here[i].empty())return;
 }
 marks(ell,unused,spare,q,0);
}
void lows(int ell,int unused,int start){
 int spare=2*e-48+ell-2*q;
 if(ell>=1&&spare>=0)prepare(ell,unused,spare);
 if(ell==4)return;
 for(int i=start;i<12;i++)for(auto a:low[i])if(fits(a,ell)){
  chosen[ell]=a;
  lows(ell+1,unused^a.me,i+1);
 }
}
void run(){
 int first=0;
 for(int len:cycles){
  for(int k=0;k<len;k++)F[bit(first+k)]=bit(first+(k+1)%len);
  first+=len;
 }
 for(int s=1;s<=V;s++){
  if(count_bits(s)>1)F[s]=F[s&-s]|F[s&(s-1)];
  pre[F[s]]=s;
 }
 for(int i=0;i<12;i++){
  low[i].clear();normal[i].clear();marked[i].clear();
  int own=bit(i);
  for(int d=3;d<=11;d++)for(int N=0;N<=V;N++){
   if((N&own)||count_bits(N)!=d||count_bits(F[N|own]&N)<3)continue;
   if(d==3)low[i].push_back({own,N,0,0});
   else normal[i].push_back({own,N,0,d-4});
   int A=V&~(N|own|F[own]);
   if(d>=6&&count_bits(A)+count_bits(F[A]&N)<=4)
    marked[i].push_back({own,N,A,d-6});
  }
 }
 for(e=26;e<=28;e++){
  q=2*e-50;
  low_sets=mark_nodes=regular_nodes=graphs=0;
  lows(0,V,0);
  cout<<"e "<<e<<" cycles";
  for(int x:cycles)cout<<" "<<x;
  cout<<" low "<<low_sets<<" marks "<<mark_nodes<<" regular "<<regular_nodes
      <<" graphs "<<graphs<<" complete"<<endl;
 }
}
void split(int n,int max_part){
 if(n==0){run();return;}
 for(int x=min(n,max_part);x>=2;x--){
  cycles.push_back(x);split(n-x,x);cycles.pop_back();
 }
}
int main(){split(12,12);}

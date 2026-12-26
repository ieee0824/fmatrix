// clang++ -std=c++17 -O3 minplanes.cpp -o minplanes && ./minplanes
// One thread. Enumerate normalized 5-bit label alphabets.
#include <cstdint>
#include <cstdio>
#include <cassert>
#include <algorithm>
using W=uint32_t;
constexpr W bit(int i){return W(1)<<i;}
inline int count(W x){return __builtin_popcount(x);}
struct Planes {
    W faces[6][96]{};
    int size[6]{};
    Planes(){
        for(int m=1;m<=31;m++)for(int v=0;v<=31;v++)if(!(v&~m)){
            W f=0;
            for(int i=0;i<32;i++)if((i&m)==v)f|=bit(i);
            int a=count(m);
            faces[a][size[a]++]=f;
        }
    }
    W iso(W s,int d)const{
        W u=0;
        for(int j=0;j<size[d];j++){
            W p=s&faces[d][j];
            u|=(p&(p-1))?0:p;
        }
        return u;
    }
} planes;
struct Best {
    int n,best=999,peak=999;
    W code=0;
    unsigned long long tests=0;
    void test(W s){
        ++tests;
        // Every family represented here has a 2-bit isolating projection.
        W a=planes.iso(s,1),b=planes.iso(s,2);
        int sum=3*n-count(a)-count(b);
        if(sum>best)return;
        W c=planes.iso(s,3);
        sum+=n-count(c);
        if(sum>best)return;
        W d=planes.iso(s,4);
        sum+=n-count(d);
        int k=d!=s?5:c!=s?4:b!=s?3:a!=s?2:1;
        if(sum<best||(sum==best&&k<peak)){best=sum;code=s;peak=k;}
    }
    void gen(W s,W left,int need){
        if(!need){test(s);return;}
        while(count(left)>=need){
            W b=left&(-left);left-=b;
            gen(s|b,left,need-1);
        }
    }
    void run(W initial){
        assert(count(initial)==n);
        test(initial);
        assert(best<3*n);
        // Translate one isolated point to 0 and permute its witness
        // bits into 0,1. All other points now avoid the face i&3==0.
        W allowed=0;
        for(int i=0;i<32;i++)if(i&3)allowed|=bit(i);
        gen(1,allowed,n-1);
        std::printf("n=%d normalized=%llu sum=%d peak=%d labels=%08x\n",n,tests-1,best,peak,code);
        int check=0;
        for(int i=0;i<32;i++)if(code&bit(i)){
            int min=6,mask=0;
            for(int m=1;m<32;m++){
                bool ok=true;
                for(int t=0;t<32;t++)if(t!=i&&(code&bit(t))&&!((i^t)&m)){ok=false;break;}
                if(ok&&count(m)<min){min=count(m);mask=m;}
            }
            std::printf(" (%d,%d)",i,mask);check+=min;
        }
        std::printf("\n");assert(check==best);
    }
};
int main(){
    W a=0,b=0;
    for(int i:{6,10,14,15,16,17,18,21,22,23,25,26,27,31})a|=bit(i);
    for(int i:{0,1,2,5,6,7,10,15,16,20,21,22,26,29,30,31})b|=bit(i);
    Best{14}.run(a);Best{16}.run(b);
}

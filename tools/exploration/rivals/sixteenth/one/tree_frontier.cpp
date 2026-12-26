// c++ -O3 -std=c++17 tree_frontier.cpp -o tree_frontier
// ./tree_frontier 2 9          # all r in [2,9], test threshold 2r-1
// ./tree_frontier 5 5 exact    # disable bounds and compute the optimum
// ./tree_frontier 7 7 plain    # keep the threshold but no outside estimate
// All modes are single-threaded and deterministic.
#include <algorithm>
#include <cassert>
#include <cstdint>
#include <cstdlib>
#include <iostream>
#include <limits>
#include <stdexcept>
#include <string>
#include <utility>
#include <vector>

namespace {
using Vec = std::vector<int>;
using Count = std::uint64_t;

// A forest attaches all its component roots to one common parent.
// Each choice refers to smaller, already finalized frontiers.
struct Choice {
    char kind;                  // e empty, m marked root, u unmarked, + union
    int size = 0, red = 0;
    std::size_t i = 0, j = 0;
};
struct State {
    Vec f;
    Choice how;
    int sum;
};
struct Cell {
    std::vector<State> states;
    Vec cap;
};
struct Statistics {
    Count attempts = 0, cut = 0, dominated = 0, discarded = 0;
    std::size_t live = 0, peak = 0;
};
bool pointwise(const Vec &x, const Vec &y) {
    assert(x.size() == y.size());
    for (std::size_t k = 0; k < x.size(); ++k)
        if (x[k] > y[k]) return false;
    return true;
}

class Check {
    const int r, n, blue, half, top, threshold;
    const bool exact, outside;
    std::vector<std::vector<Cell>> layers;
    Statistics stats;
    Vec work;
    Cell &cell(int s, int a) { return layers[s][a]; }
    const Cell &cell(int s, int a) const { return layers[s][a]; }

    // A subtree of size s<=2r-2 can be queried at any k=0..min(s,r).
    // All other r-k targets can fit outside it.
    void prepare(Cell &c, int s, int a) {
        c.cap.resize(std::min(r, s)+1);
        for (int k=0; k<int(c.cap.size()); ++k) {
            const int a0 = r-a, b0 = blue-(s-a), k0 = r-k;
            const int gain = std::min(k0,b0);
            const int lost = a0-k0+gain;
            // Choose as many blue points as possible outside. Every gained
            // or lost point other than the attachment parent consumes at
            // least one incident outside edge in its respective direction.
            int lb = std::max(gain,lost) - int(k0!=a0);
            if (k0>a0 && b0>k0) lb = gain; // skip the parent if it is blue
            if (!outside) lb = 0;
            c.cap[k] = exact ? std::numeric_limits<int>::max() : threshold-1-lb;
        }
    }
    // Every survivor is a real forest. A smaller vector replaces a larger
    // one under both max-plus union and addition of a component root.
    void insert(Cell &c, Choice how) {
        int sum = 0;
        for (int x:work) sum += x;
        for (const State &z:c.states) {
            if (z.sum<=sum && pointwise(z.f,work)) {
                ++stats.dominated;
                return;
            }
        }
        std::size_t j=0;
        for (std::size_t i=0; i<c.states.size(); ++i) {
            State &z=c.states[i];
            if (sum<z.sum && pointwise(work,z.f)) { ++stats.discarded; continue; }
            if (i!=j) c.states[j]=std::move(z);
            ++j;
        }
        c.states.resize(j);
        c.states.push_back(State{work,how,sum});
        stats.peak=std::max(stats.peak,c.states.size());
    }
    void component(Cell &c, int s, int a, int mark) {
        const auto &children=cell(s-1,a-mark).states;
        const int lim=std::min(s,r);
        work.resize(lim+1);
        for (std::size_t i=0; i<children.size(); ++i) {
            ++stats.attempts;
            const Vec &v=children[i].f;
            bool ok=true;
            for (int k=0; k<=lim; ++k) {
                int x = k<int(v.size()) ? v[k] : -1;
                if (k) x=std::max(x,v[k-1]);
                x+=std::abs(a-k);
                if (x>c.cap[k]) { ok=false; break; }
                work[k]=x;
            }
            if (!ok) { ++stats.cut; continue; }
            insert(c,Choice{mark?'m':'u',0,0,i,0});
        }
    }
    void join(Cell &c, int s, int a, int p, int b) {
        const auto &left=cell(p,b).states;
        const auto &right=cell(s-p,a-b).states;
        const bool same=(p==s-p && b==a-b);
        int lim=std::min(s,r);
        work.resize(lim+1);
        for (std::size_t i=0; i<left.size(); ++i) {
            const Vec &x=left[i].f;
            for (std::size_t j=same?i:0; j<right.size(); ++j) {
                ++stats.attempts;
                const Vec &y=right[j].f;
                bool ok=true;
                // Most failures are at k=0 or max k. Check ends first.
                for (int h=0;h<=lim;++h) {
                    const int k=(h&1) ? lim-(h/2) : h/2;
                    const int lo=std::max(0,k-int(y.size())+1);
                    const int hi=std::min(k,int(x.size())-1);
                    int best=-1;
                    for (int u=lo;u<=hi;++u) best=std::max(best,x[u]+y[k-u]);
                    if (best>c.cap[k]) { ok=false; break; }
                    work[k]=best;
                }
                if (!ok) { ++stats.cut; continue; }
                insert(c,Choice{'+',p,b,i,j});
            }
        }
    }
    // Reconstruct one candidate and verify its cost independently by the
    // direct rooted-child recurrence. Vertex order is always parent first.
    void expand(int s,int a,std::size_t index,int parent,Vec &par,Vec &mark) const {
        const Choice z=cell(s,a).states.at(index).how;
        if (z.kind=='e') { assert(s==0); return; }
        if (z.kind=='+') {
            expand(z.size,z.red,z.i,parent,par,mark);
            expand(s-z.size,a-z.red,z.j,parent,par,mark);
        } else {
            const int x=int(par.size());
            par.push_back(parent); mark.push_back(z.kind=='m');
            expand(s-1,a-mark.back(),z.i,x,par,mark);
        }
    }
    void verify(const Vec &par,const Vec &mark,int predicted) const {
        if (int(par.size())!=n || mark.size()!=par.size()) throw std::runtime_error("bad witness size");
        std::vector<Vec> costs(n,Vec(2,0));
        Vec total=mark;
        for (int v=n-1;v>0;--v) {
            int u=par[v];
            if (u<0 || u>=v) throw std::runtime_error("bad witness edge");
            Vec merged(costs[u].size()+costs[v].size()-1,-1);
            for (int i=0;i<int(costs[u].size());++i)
                for (int j=0;j<int(costs[v].size());++j)
                    merged[i+j]=std::max(merged[i+j],costs[u][i]+costs[v][j]+std::abs(j-total[v]));
            total[u]+=total[v];
            costs[u]=std::move(merged);
        }
        if (total[0]!=r || costs[0].at(r)!=predicted) throw std::runtime_error("witness cost mismatch");
    }
    void result() const {
        int best=std::numeric_limits<int>::max();
        int pbest=-1,abest=-1,mbest=-1;
        std::size_t ibest=0,jbest=0;
        Count pairs=0;
        // The attachment parent is a centroid. Its two side forests have
        // sizes between r and 2r-2 inclusive. Only k=r or k=r-1 is needed.
        for (int m=0;m<=1;++m) {
            const int all=r-m;
            for (int p=r; 2*p<=n-1; ++p) {
                int q=n-1-p;
                for (int a=std::max(0,all-q);a<=std::min(all,p);++a) {
                    int b=all-a;
                    if (p==q && a>b) continue;
                    const auto &L=cell(p,a).states;
                    const auto &R=cell(q,b).states;
                    for (std::size_t i=0;i<L.size();++i)
                        for (std::size_t j=(p==q && a==b)?i:0;j<R.size();++j) {
                            ++pairs;
                            int worst=0;
                            for (int k=0;k<=r;++k) {
                                int z=R[j].f[r-k];
                                if (k<r) z=std::max(z,R[j].f[r-1-k]);
                                worst=std::max(worst,L[i].f[k]+z);
                                if (worst>=best) break;
                            }
                            if (worst<best) {
                                best=worst; mbest=m; pbest=p; abest=a; ibest=i; jbest=j;
                            }
                        }
                }
            }
        }
        std::cout<<"r "<<r<<" n "<<n<<" bound "<<threshold
                 <<" candidates "<<stats.attempts<<" cutoff "<<stats.cut
                 <<" dominated "<<stats.dominated<<" removed "<<stats.discarded
                 <<" kept "<<stats.live<<" max_cell "<<stats.peak<<" pairs "<<pairs;
        if (!exact && best>=threshold) {
            std::cout<<" CERTIFIED optimum "<<threshold<<" (star)"<<std::endl;
            return;
        }
        if (pbest<0) throw std::runtime_error("no witness in exact mode");
        Vec par(1,-1),mark(1,mbest);
        expand(pbest,abest,ibest,0,par,mark);
        expand(n-1-pbest,r-mbest-abest,jbest,0,par,mark);
        verify(par,mark,best);
        std::cout<<(best<threshold?" COUNTEREXAMPLE":" EXACT")<<" optimum "<<best<<" checked"<<std::endl;
        std::cout<<"parent"; for (int x:par) std::cout<<' '<<x;
        std::cout<<"\nmarked"; for (int x:mark) std::cout<<' '<<x;
        std::cout<<std::endl;
    }
public:
    Check(int rr, const std::string &mode):r(rr),n(3*rr-1),blue(2*rr-1),
        half(n/2),top(2*rr-2),threshold(2*rr-1),exact(mode=="exact"),
        outside(mode=="bound"),layers(top+1) {}
    void run() {
        for (int s=0;s<=top;++s) {
            layers[s].resize(std::min(s,r)+1);
            for (int a=0;a<=std::min(s,r);++a) {
                Cell &c=cell(s,a);
                prepare(c,s,a);
                if (!s) c.states.push_back(State{Vec(1,0),Choice{'e'},0});
                if (s && s<=half) {
                    if (a>0) component(c,s,a,1);
                    if (a<s) component(c,s,a,0);
                }
                for (int p=1;2*p<=s;++p) {
                    for (int b=std::max(0,a-(s-p));b<=std::min(a,p);++b) {
                        if (2*p==s && 2*b>a) continue;
                        join(c,s,a,p,b);
                    }
                }
                stats.live+=c.states.size();
            }
        }
        result();
    }
};
}
int main(int argc,char **argv) {
    try {
        int start=argc>1?std::stoi(argv[1]):2;
        int finish=argc>2?std::stoi(argv[2]):start;
        std::string mode=argc>3?argv[3]:"bound";
        if (start<2 || start>finish || finish>128 || (mode!="bound" && mode!="plain" && mode!="exact"))
            throw std::runtime_error("usage: tree_frontier [first_r [last_r [bound|plain|exact]]]");
        for (int r=start;r<=finish;++r) Check(r,mode).run();
    } catch (const std::exception &e) {
        std::cerr<<e.what()<<'\n';
        return 1;
    }
}

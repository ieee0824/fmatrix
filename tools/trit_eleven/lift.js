"use strict"

// K=11, central rank-seven domains with 80 or 96 vertices.
const {insist,gcd,dot,pivots,layers,certify}=require("./slices.js")
const {directions,shortNormals}=require("./seven.js")

const seq=n=>Array.from({length:n},(_,i)=>i)
const sum=x=>x.reduce((a,b)=>a+b,0)
function weight(x) {
    x=x-((x>>>1)&0x55555555)
    x=(x&0x33333333)+((x>>>2)&0x33333333)
    return (((x+(x>>>4))&0x0f0f0f0f)*0x01010101)>>>24
}
function* pick(n,k,start=0) {
    if (!k) {yield [];return}
    for (let i=start;i<=n-k;i++)
        for (const tail of pick(n,k-1,i+1)) yield [i,...tail]
}

// Four difference rows give a normal by signed 4-by-4 minors.
function det(A) {
    if (A.length===1) return A[0][0]
    return A[0].reduce((s,x,j)=>s+(x?(j%2?-x:x)*
        det(A.slice(1).map(r=>r.filter((_,i)=>i!==j))):0),0)
}
function bases(D) {
    const out=[]
    for (const ids of pick(D.length,5)) {
        const A=ids.slice(1).map(i=>D[i].map((x,j)=>x-D[ids[0]][j]))
        const n=seq(5).map(j=>(j%2?-1:1)*det(A.map(r=>r.filter((_,k)=>k!==j))))
        if (n.some(Boolean)) out.push([ids.reduce((m,i)=>m|(1<<i),0),n])
    }
    return out
}
function rankMasks(D,bases) {
    const flats=new Set()
    for (const [m,n] of bases) {
        const c=dot(n,D[31-Math.clz32(m)])
        const h=D.reduce((a,x,i)=>dot(n,x)===c?a|(1<<i):a,0)
        flats.add(h)
    }
    const small=new Uint8Array(1<<D.length)
    for (const h of flats) for (let x=h;x;x=(x-1)&h) small[x]=1
    small[0]=1
    return small
}
// Subset zeta transform with union: mark every vertex lying in at
// least one usable five-set contained in a given projected mask.
function coverage(table,bases) {
    table.fill(0)
    for (const m of bases) table[m]=m
    const n=table.length
    for (let bit=1;bit<n;bit*=2) {
        for (let chunk=0;chunk<n;chunk+=bit*2)
            for (let j=chunk;j<chunk+bit;j++) table[j+bit]|=table[j]
    }
}
function connected(m,bases) {
    const adj=new Int32Array(24)
    for (const b of bases) if (!(b&~m))
        for (let x=b;x;x&=x-1) adj[31-Math.clz32(x&-x)]|=b
    const k=2*weight(m)-44
    for (let a=m;a;a&=a-1) {
        const x=adj[31-Math.clz32(a&-a)]
        for (let b=a&~x;b;b&=b-1) {
            if (weight(x&adj[31-Math.clz32(b&-b)])<=k) return false
        }
    }
    return true
}

// Retain the scale of the full target when normalizing its projection.
// For s=4, the support is the octahedron in the coordinates
// (x1+x2-1,x1+x3-1,x1+x4-1), so signed permutations are allowed.
function methods(s) {
    const w=seq(8).map(i=>Number(i<s)),byVisible=new Map()
    for (const t of directions(w)) {
        for (const bits of pick(8-s,6-s)) {
            const hidden=t.slice(s).filter((x,i)=>!bits.includes(i))
            const z=t.slice(0,s-1).concat(bits.map(i=>t[s+i]))
            if (s===4) {
                const [u,v,r]=z
                const [a,b,c]=[Math.abs(u+v),Math.abs(u+r),Math.abs(v+r)].sort((x,y)=>y-x)
                const j=(a+b+c)/2
                insist(Number.isInteger(j),"octahedron")
                z.splice(0,3,j,a-j,b-j)
            }
            const target=z.slice(0,s-1).concat(-sum(z.slice(0,s-1)),z.slice(s-1),hidden)
            const d=z.reduce(gcd,0),visible=d?z.map(x=>x/d):z
            const key=visible.join()
            if (!byVisible.has(key)) byVisible.set(key,{z:visible,full:new Map()})
            byVisible.get(key).full.set(target.join(),target)
        }
    }
    return [...byVisible.values()]
}

function shape(s) {
    const support=seq(1<<(s-1)).map(i=>seq(s-1).map(j=>i>>j&1))
            .filter(t=>[s>>1,(s>>1)-1].includes(sum(t)))
    const free=seq(1<<(6-s)).map(i=>seq(6-s).map(j=>i>>j&1))
    return support.flatMap(t=>free.map(x=>t.concat(x)))
}
function maximal(S,n) {
    const lookup=new Set(S),upper=[]
    for (const p of S) {
        let keep=true
        for (let x=(n-1)^p;x;x&=x-1) if (lookup.has(p|(x&-x))) { keep=false; break }
        if (keep) upper.push(p)
    }
    return upper
}

// For n lifts of one support pattern the sum of all projection
// sizes is at least ceil(C(r,2) n^(k/r)). Minimize its sum over a
// total of 44 lifts by dynamic programming. Only integer comparisons.
function entropy(s) {
    const r=8-s,k=r-2,pairs=r*(r-1)/2
    const width=1<<k, mask=(1<<width)-1
    const lb=[0]
    for (let n=1;n<=1<<r;n++) {
        let t=0
        while(BigInt(t)**BigInt(r)<BigInt(pairs)**BigInt(r)*BigInt(n)**BigInt(k)) t++
        lb.push(t)
    }
    return (P,I,m)=>{
        let d=new Uint16Array(45).fill(900)
        d[0]=0
        for (;P;P>>>=width,I>>>=width) {
            const p=weight(P&mask),i=weight(I&mask)
            if (!p)continue
            const a=new Uint16Array(45).fill(900)
            for(let j=0;j<=44;j++)if(d[j]<900){
                for(let n=p;n<=2*(p+i)&&n+j<=44;n++)
                    if(d[j]+lb[n]<a[j+n])a[j+n]=d[j]+lb[n]
            }
            d=a
        }
        return d[44]<=m*pairs
    }
}

function rectangles(D) {
    const sums=new Map(),out=[]
    for (const [a,b] of pick(D.length,2)) {
        const k=D[a].map((x,j)=>x+D[b][j]).join()
        const p=(1<<a)|(1<<b)
        if (!sums.has(k)) sums.set(k,[])
        for (const q of sums.get(k)) out.push(p|q)
        sums.get(k).push(p)
    }
    return out
}
function longLayers(D,R,B) {
    const seen=new Set(),L=[]
    for (const [m,n] of B) {
        const c=dot(n,D[31-Math.clz32(m)])
        const h=D.reduce((a,x,i)=>dot(n,x)===c?a|(1<<i):a,0)
        if (weight(h)<6||seen.has(h)) continue
        seen.add(h)
        const rect=R.filter(y=>!(y&~h))
        L.push({h,rect})
    }
    return L.sort((a,b)=>weight(b.h)-weight(a.h))
}
// Every visible parallelogram in a full four-flat gives an equation
// on the last hidden coordinate. Count independent equations mod 2.
// A rank of m-6 also suffices over the reals (the affine kernel
// already has dimension six).
function constrained(D,L,p) {
    const needed=weight(p)-6, rows=new Int32Array(24)
    let count=0
    for (const {h,rect} of L) {
        const common=p&h
        if (weight(common)<6 || pivots(D.filter((_,i)=>common>>i&1)).length!==5) continue
        for (let x of rect) if (!(x&~p)) {
            while (x) {
                const i=31-Math.clz32(x)
                if (!rows[i]) {
                    rows[i]=x
                    if (++count===needed) return true
                    break
                }
                x^=rows[i]
            }
        }
    }
    return false
}

// P is the projection of 44 selected vertices. k=|P|.
// I contains vertices in no useful five-point subset of P.
// Each point outside I permits at most two lifts. Points of I
// permit at most four. Therefore k+|I| must reach 22.
function scan(s) {
    const D=shape(s),Z=methods(s)
    const B=bases(D),small=rankMasks(D,B),R=rectangles(D)
    const n=1<<D.length,table=new Int32Array(n),possible=entropy(s)
    const pop=new Uint8Array(n)
    for (let m=1;m<n;m++) pop[m]=pop[m>>1]+(m&1)
    const kept=[]
    const stats={s,visible:Z.length,dense:0,special:0,raw:0,priced:0,upper:0}
    for (const {z,full} of Z) {
        const T=B.filter(([m,t])=>!dot(z,t)),L=longLayers(D,R,T)
        const usable=T.map(([m])=>m)
        coverage(table,usable)
        const acceptable=[]
        for (let p=1;p<n;p++) {
            const k=pop[p]
            if (k<11 || small[p]) continue
            const I=p^table[p]
            if (k+pop[I]<22) continue
            if (k>=22) {
                // Audit ALL projections this large. A missing free axis
                // may require changing which two coordinates are hidden.
                insist(!I && connected(p,usable),"double-lift connectivity")
                stats.dense++
                if (!constrained(D,L,p)) {
                    // These cases have a separate three-plane proof.
                    insist(s===4 && z.join()==="3,-1,-1,3,3","dense direction "+z)
                    stats.special++
                }
                continue
            }
            stats.raw++
            if (!possible(p,I,k)) continue
            stats.priced++
            acceptable.push(p)
        }
        // A certificate for ALL 44-subsets above a superset also
        // certifies its subsets. Immediate containment is sufficient.
        const upper=maximal(acceptable,n)
        stats.upper+=upper.length
        if (upper.length) kept.push({full:[...full.values()],upper})
    }
    insist(stats.visible===[33,45,94,43][s-3],"visible targets")
    insist(stats.dense===Z.length*(D.length===24 ? 301:0),"dense coverage")
    insist(stats.special===(s===4 ? 301:0),"exception count")
    insist(stats.upper===[0,49,130,2645][s-3],"projection masks")
    console.log(JSON.stringify(stats))
    return kept
}

function expand(D,s) {
    return D.flatMap(q=>{
        const next=(s>>1)-sum(q.slice(0,s-1))
        insist(next===0||next===1,"bad lift")
        return seq(4).map(h=>q.slice(0,s-1).concat(next,q.slice(s-1),h&1,h>>1))
    })
}
function before(p,n) {
    const mask=[0,0,0]
    for (let i=0;i<n;i+=4) if (!(p>>(i>>2)&1)) mask[i>>5]|=15<<(i&31)
    return mask
}
function back(s,groups,cap) {
    const D=expand(shape(s),s)
    const L=layers(D,shortNormals(4))
    const remaining=[],stats={s,cap,nodes:0,count:0}
    for (const {full,upper} of groups) for (const z of full) {
        const A=L.filter(t=>!dot(t.normal,z))
        const left=[]
        for (const p of upper) {
            stats.count++
            if (!certify(D,A,z,cap,stats,7,255,before(p,D.length))) left.push(p)
        }
        if (left.length) remaining.push({s,full:[z],upper:left})
    }
    stats.pending=remaining.reduce((a,g)=>a+g.upper.length,0)
    insist(stats.count===[0,490,1950,39655][s-3],"lift count")
    console.log(JSON.stringify(stats))
    return remaining
}

for (const s of [3,4,5,6]) {
    const kept=scan(s)
    const todo=back(s,kept,100000)
    insist(!todo.length,"remaining lifts "+s)
}

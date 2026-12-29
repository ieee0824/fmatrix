"use strict"

// Compare residual slopes for every large rank-seven plane with at
// most 70 vertices. Larger central sections are checked separately.
const {insist,gcd,dot,pivots,layers,certify}=require("./slices.js")

const axes=Array.from({length:8},(_,i)=>i)
const cube=Array.from({length:256},(_,x)=>axes.map(i=>(x>>i)&1))

// For two ternary edges u,v take a=n.u, b=n.v, z=bu-av. Reversals
// and interchange allow 0<a<=b. Permute equal-weight coordinates,
// and complement zero-weight bits (simultaneous sign changes on u,v).
// The five representatives at a free bit are ++,+0,+-,0+,00.
function* pairs(n) {
    const u=[], v=[]
    function* fill(i,last) {
        if (i===8) {
            const a=dot(n,u), b=dot(n,v)
            if (a>0 && b>=a) yield [u,v,a,b]
            return
        }
        const start=i && n[i]===n[i-1] ? last:0
        for (let j=start;j<(n[i]?9:5);j++) {
            u[i]=1-Math.floor(j/3)
            v[i]=1-j%3
            yield* fill(i+1,j)
        }
    }
    yield* fill(0,0)
}
function canonical(z,n) {
    function normalized(sign) {
        const out=[]
        for (let i=0;i<8;) {
            let j=i+1
            while (j<8 && n[j]===n[i]) j++
            const a=z.slice(i,j).map(x=>n[i]?sign*x:Math.abs(x))
            out.push(...a.sort((x,y)=>y-x))
            i=j
        }
        return out
    }
    const p=normalized(1), q=normalized(-1)
    return p.join()<q.join()?p:q
}

// We only use sufficient witnesses. In a hyperplane lambda.x=t with
// lambda.z=0, seven affinely independent B vertices span the whole
// dimension-six layer of D. Its difference space therefore contains z.
function* supports(r,i=0,prefix=[]) {
    if (!r) {
        yield prefix
        return
    }
    for (let j=i;j<8;j++) yield* supports(r-1,j+1,prefix.concat(j))
}
function* shortNormals(max) {
    for (let r=1;r<=max;r++) for (const support of supports(r)) {
        for (let m=0;m<(1<<(r-1));m++) {
            const a=Array(8).fill(0)
            support.forEach((j,k)=>{a[j]=m>>k&1?1:-1})
            yield a
        }
    }
}

function* widerNormals(z) {
    const a=Array(8).fill(0), p=z.findIndex(x=>x!==0)
    function* fill(i,sum,started) {
        if (i===8) {
            if (sum%z[p]!==0 || Math.abs(sum/z[p])>2) return
            a[p]=-sum/z[p]
            if (a.reduce(gcd,0)===1) yield a.slice()
            return
        }
        if (i===p) {
            yield* fill(i+1,sum,started)
            return
        }
        for (let x=started?-2:0;x<=2;x++) {
            a[i]=x
            yield* fill(i+1,sum+z[i]*x,started||x!==0)
        }
    }
    yield* fill(0,0,false)
}

// Since the largest coefficient is nonzero, deleting that coordinate is
// an affine bijection on the plane. All primitive coefficients are bounded
// by 32, the Hadamard bound on binary 7x7 minors after translating a
// simplex vertex to zero by flips. Enumerate nonnegative sorted normals.
// Complementing all bits maps the level c to sum(w)-c.
function domains() {
    const out=[], counts=Array(9).fill(0)
    let primitive=0, levels=0
    function walk(w,hi,hist,g) {
        const k=w.length
        counts[k]++
        if (k===8) {
            if (g!==1) return
            primitive++
            for (let c=0;2*c<hist.length;c++) {
                if (hist[c]<44) continue
                levels++
                const points=[]
                for (let x=0;x<256;x++) if (dot(cube[x],w)===c) points.push(x)
                insist(points.length===hist[c], "frequency")
                if (pivots(points.map(i=>cube[i])).length===8) out.push({w,c,D:points.map(i=>cube[i])})
            }
            return
        }
        for (let x=hi;x>=(k===0?1:0);x--) {
            const a=Array(hist.length+x).fill(0)
            for (let j=0;j<hist.length;j++) {
                a[j]+=hist[j]
                a[j+x]+=hist[j]
            }
            if (Math.max(...a)*(1<<(7-k)) >= 44) walk(w.concat(x),x,a,gcd(g,x))
        }
    }
    walk([],32,[1],0)
    return {counts,primitive,levels,out}
}

// Assign every possible positive height to one of three classes.
// For every within-class pair prove equal residual slopes, including
// repeated heights. This suffices to bound the number of slopes by three.
function directions(w) {
    const sum=w.reduce((a,b)=>a+b)
    const groups=sum===3 ? [[1],[2],[3]]
                 : sum===4 ? [[1],[2,4],[3]]
                 : sum===5 ? [[1,3],[2,4],[5]]
                 : sum===6 ? [[1,3],[2,4,6],[5]]
                 : [[1,7,10,11],[2,4,8,12],[3,5,6,9]]
    const color=Array.from({length:sum+1},(_,i)=>groups.findIndex(g=>g.includes(i)))
    insist(!color.slice(1).includes(-1),"uncovered height")
    const out=new Map()
    for (const [u,v,a,b] of pairs(w)) {
        if (color[a]!==color[b]) continue
        const t=u.map((x,i)=>b*x-a*v[i])
        const d=t.reduce(gcd,0)
        if (!d) continue
        const z=canonical(t.map(x=>x/d),w)
        out.set(z.join(),z)
    }
    return [...out.values()]
}

function prove({w,c,D}) {
    const key=w.join("")+":"+c
    const Z=directions(w)
    const stats={key,size:D.length,directions:Z.length,nodes:0}
    const L=layers(D,shortNormals(4))
    const left=Z.filter(z=>!certify(D,L,z,150000,stats))
    stats.wide=left.length
    for (const z of left) {
        const full=layers(D,widerNormals(z))
        insist(certify(D,full,z,Infinity,stats),"unresolved "+key+" "+z)
    }
    return stats
}

function main() {
    const {counts,primitive,levels,out}=domains()
    insist(counts.join()==="1,32,560,1824,4064,6800,7876,7982,8078" &&
           primitive===5024 && levels===6006 && out.length===34,"normal classes")
    const countsByKind=[0,0,0]
    const total={planes:0,directions:0,nodes:0,wide:0}
    const large=[]
    for (const t of out) {
        if (t.D.length>70) {
            large.push(t.w.join("")+":"+t.c)
            continue
        }
        const stats=prove(t)
        console.log(JSON.stringify(stats))
        countsByKind[t.w[0]>1 ? 0 : t.D.length<=64 ? 1 : 2]++
        total.planes++
        for (const k of ["directions","nodes","wide"]) total[k]+=stats[k]
    }
    insist(countsByKind.join()==="23,3,2","small domains")
    insist(large.join()==="11111100:3,11111000:2,11110000:2,11100000:1,11000000:1,10000000:0",
           "remaining domains")
    console.log(JSON.stringify(total))
}

if (require.main===module) main()
module.exports = {directions,shortNormals}

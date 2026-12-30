"use strict"

function insist(ok, message) {
    if (!ok) throw Error(message)
}
function gcd(a,b) {
    return b ? gcd(b,a%b) : Math.abs(a)
}
function dot(x,y) {
    let s=0
    for (let i=0;i<x.length;i++) s+=x[i]*y[i]
    return s
}
function weight(x) {
    x=x-((x>>>1)&0x55555555)
    x=(x&0x33333333)+((x>>>2)&0x33333333)
    return (((x+(x>>>4))&0x0f0f0f0f)*0x01010101)>>>24
}

// The affine dimension of the full domain is at most 7. No proper
// minor through order 8 reaches 127 (binary Hadamard bound < 77).
// A rank over this prime therefore suffices. Column 0 is always
// retained, so the other pivots give a binary affine projection.
function pivots(points) {
    const rows=[], cols=[]
    for (const x of points) {
        const a=[1,...x]
        for (let j=0;j<rows.length;j++) {
            const r=rows[j], p=cols[j], u=a[p], v=r[p]
            if (!u) continue
            for (let i=0;i<a.length;i++) a[i]=(a[i]*v-u*r[i])%127
        }
        const p=a.findIndex(x=>x!==0)
        if (p<0) continue
        rows.push(a)
        cols.push(p)
        if (cols.length===8) break
    }
    return cols
}

// A candidate layer Q has dimension r=5 or 6. To lose dimension,
// the retained subset of Q must lie in a proper affine parity class
// after the following integral affine changes of coordinates.
// If an affine parity equation holds on the entire layer, subtract its
// constant and replace a participating coordinate by half that form.
// This is an invertible affine change on reals and remains integral on
// the layer. It halves a fixed nonzero simplex determinant each time.
// The starting 6x6 binary determinant is <15 by Hadamard, so this terminates.
// Every subset of lower real rank has all maximal minors zero,
// including mod 2. Removing one parity class is only a necessary
// condition. Keep both choices and all nonzero forms, discard a cut
// only when it includes an already retained cut.
function parityCuts(D,indices,cols) {
    const r=cols.length-1
    const points=indices.map(i=>cols.slice(1).map(k=>D[i][k-1]))
    let low=0, high=0, top=0
    for (const i of indices) {
        if (i<32) low|=1<<i
        else if (i<64) high|=1<<(i-32)
        else top|=1<<(i-64)
    }
    const u=new Int32Array(64), v=new Int32Array(64), w=new Int32Array(64)
    for (let step=0;step<=3;step++) {
        for (let j=0;j<r;j++) {
            let a=0,b=0,c=0
            for (let k=0;k<indices.length;k++) if (points[k][j]&1) {
                const i=indices[k]
                if (i<32) a|=1<<i
                else if (i<64) b|=1<<(i-32)
                else c|=1<<(i-64)
            }
            u[1<<j]=a
            v[1<<j]=b
            w[1<<j]=c
        }
        const masks=[]
        let flat=0,sign=0
        for (let m=1;m<(1<<r);m++) {
            const bit=m&-m
            const a=u[m]=u[m^bit]^u[bit], b=v[m]=v[m^bit]^v[bit], c=w[m]=w[m^bit]^w[bit]
            if ((!a&&!b&&!c)||(a===low&&b===high&&c===top)) {
                flat=m
                sign=(!a&&!b&&!c)?0:1
                break
            }
            const k=weight(a)+weight(b)+weight(c)
            masks.push([a,b,c,k],[low^a,high^b,top^c,indices.length-k])
        }
        if (!flat) {
            masks.sort((a,b)=>a[3]-b[3])
            const cuts=[]
            for (const [a,b,c,k] of masks) {
                if (cuts.some(([x,y,z])=>!(x&~a)&&!(y&~b)&&!(z&~c))) continue
                cuts.push([a,b,c,k])
            }
            return {indices,low,high,top,cuts,cost:cuts[0][3],count:indices.length}
        }
        const p=31-Math.clz32(flat)
        for (const x of points) {
            let sum=-sign
            for (let j=0;j<r;j++) if (flat>>j&1) sum+=x[j]
            insist(sum%2===0, "parity change")
            x[p]=sum/2
        }
    }
    throw Error("Too many parity reductions")
}

// An integer normal is a test only if the layer spans a codimension
// one subspace. On this layer, z belongs to its direction space iff
// normal.z=0 (z is already in the domain's direction space). Two
// normals defining the same set of points give the same test.
function layers(D,normals,rank=7) {
    insist((rank===6||rank===7) && D.length<=96 && pivots(D).length===rank+1,
           "unsupported domain")
    const seen=new Set(), out=[]
    for (const normal of normals) {
        const groups=new Map()
        for (let i=0;i<D.length;i++) {
            const value=dot(D[i],normal)
            if (!groups.has(value)) groups.set(value,[])
            groups.get(value).push(i)
        }
        for (const indices of groups.values()) {
            if (indices.length<rank) continue
            const key=indices.join()
            if (seen.has(key)) continue
            seen.add(key)
            const cols=pivots(indices.map(i=>D[i]))
            if (cols.length!==rank) continue
            const axes=normal.reduce((m,x,j)=>x ? m | (1<<j) : m,0)
            out.push({normal,axes,...parityCuts(D,indices,cols)})
        }
    }
    return out.sort((a,b)=>b.cost-a.cost||b.count-a.count)
}

// Look for a counterexample B contained in D. The masks a,b,c
// describe deleted points. "true" means the entire current branch
// was ruled out. A node limit can only return false. For rank 6,
// axesOK restricts which coordinate of z may be eliminated, to
// satisfy the determinant coefficient bound. At rank 7 the bound
// applies to every projection.
function certify(D,allLayers,z,limit,stats,rank=7,axesOK=255,deleted=[0,0,0]) {
    const budget=D.length-44
    const active=[]
    for (const L of allLayers) if (dot(L.normal,z)===0 && (L.axes & axesOK)) {
        if (L.cost>budget) return true
        active.push(L)
    }
    let nodes=0
    function walk(start,a,b,c,used) {
        if (++nodes>limit) return false

        const left=budget-used
        let pick=-1, best=0, population=0
        for (let i=start;i<active.length;i++) {
            const L=active[i], lost=weight(a&L.low)+weight(b&L.high)+weight(c&L.top)
            const need=L.cost-lost, count=L.count-lost
            if (need>left) return true
            if (count<rank) continue
            if (need>best || (need===best && count>population)) {
                best=need
                population=count
                pick=i
            }
        }
        if (best===0) {
            pick=-1
            find: for (let i=start;i<active.length;i++) {
                const L=active[i], lost=weight(a&L.low)+weight(b&L.high)+weight(c&L.top)
                if (L.count-lost<rank) continue
                for (const mask of L.cuts) {
                    if (mask[3]>lost) break
                    if (!(mask[0]&~a)&&!(mask[1]&~b)&&!(mask[2]&~c)) continue find
                }
                pick=i
                break
            }
            if (pick<0) {
                // The surviving layer may have full real rank despite
                // an earlier parity constraint. Saturate its coordinates
                // again. New cuts contain only previously surviving points.
                const present=j=>!(([a,b,c][j>>5]>>>(j&31))&1)
                for (const H of active) {
                    const ids=H.indices.filter(present)
                    if (ids.length<rank) continue
                    const cols=pivots(ids.map(j=>D[j]))
                    if (cols.length!==rank) continue
                    if (used===budget) return true
                    const C=parityCuts(D,ids,cols)
                    for (const [x,y,w,k] of C.cuts) {
                        if (k>left) break
                        if (!walk(start,a|x,b|y,c|w,used+k)) return false
                    }
                    return true
                }
                return pivots(D.filter((_,j)=>present(j))).length<=rank
            }
        }
        const L=active[pick], temp=active[start]
        active[pick]=temp
        active[start]=L
        const cut=left+weight(a&L.low)+weight(b&L.high)+weight(c&L.top)
        for (const mask of L.cuts) {
            if (mask[3]>cut) break
            const x=a|mask[0], y=b|mask[1], w=c|mask[2], cost=weight(x)+weight(y)+weight(w)
            if (cost>budget) continue
            if (!walk(start+1,x,y,w,cost)) return false
        }
        active[start]=temp
        active[pick]=L
        return true
    }
    const initial=weight(deleted[0])+weight(deleted[1])+weight(deleted[2])
    insist(initial<=budget,"deletions exceed budget")
    const ok=walk(0,...deleted,initial)
    stats.nodes+=nodes
    return ok
}


module.exports = {insist,gcd,dot,pivots,layers,certify}

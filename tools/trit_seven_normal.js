#!/usr/bin/env node
// Self-contained check of the non-unit normals in dimension 7.
// If >=38 binary 8-vectors have affine rank seven and the primitive
// normal has an absolute coefficient >=2, one can select a simplex of
// eight points with bounded mixed minors. Integer operations only.
"use strict"

function insist(ok, why) {
    if (!ok) throw Error(why)
}

function gcd(a, b) {
    return b ? gcd(b, a % b) : a
}

const cube = Array.from({length:256}, (_,i) => Array.from({length:8}, (_,j) => (i>>j)&1))
const dot = (u,v) => u.reduce((n,x,i) => n+x*v[i],0)
const unit = cube.slice(0,8).map((_,j) => cube[1<<j])
const forms = cube.map(x => [1,...x.slice(1)])

// At depth k the rows L_i satisfy L_i(x_j)=d*[i==j] on the k selected
// affine points x_j. Bordering by x updates them by exact fraction-free
// elimination. At k=8 the rows are interpolation cofactors.
function extend(rows,d,k,x) {
    let p=k
    while (p<8 && dot(rows[p],x)===0) p++
    if (p===8) return null
    const h=rows[p], b=dot(h,x), next=[]
    for (let j=0;j<8;j++) {
        if (j===k) {
            next.push(h)
            continue
        }
        const old=rows[j===p ? k:j], v=dot(old,x)
        const z=old.map((u,i) => (b*u-v*h[i])/d)
        insist(z.every(Number.isSafeInteger) && z.every(q => Math.abs(q)<=4096), "elimination")
        next.push(z)
    }
    return [next,b]
}

function spans(points) {
    let rows=unit,d=1,k=0
    for (const x of points) {
        const e=extend(rows,d,k,forms[x])
        if (!e) continue
        rows=e[0]
        d=e[1]
        if (++k===8) return true
    }
    return false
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
                if (hist[c]<38) continue
                levels++
                const points=[]
                for (let x=0;x<256;x++) if (dot(cube[x],w)===c) points.push(x)
                insist(points.length===hist[c], "frequency")
                if (spans(points)) out.push({w,c,points})
            }
            return
        }
        for (let x=hi;x>=(k===0?2:0);x--) {
            const a=Array(hist.length+x).fill(0)
            for (let j=0;j<hist.length;j++) {
                a[j]+=hist[j]
                a[j+x]+=hist[j]
            }
            if (Math.max(...a)*(1<<(7-k)) >= 38) walk(w.concat(x),x,a,gcd(g,x))
        }
    }
    walk([],32,[1],0)
    insist(counts.join()==="1,31,558,1821,4060,7515,10526,13313,14440" &&
           primitive===9212 && levels===10852 && out.length===50, "normal classes")
    return out
}

function proveDomain({w,c,points}) {
    const m=w[0], l1=w.reduce((p,q)=>p+q,0), l2=dot(w,w)
    const chosen=[], visits=Array(8).fill(0)
    let candidates=0, skipped=0
    // Each cofactor corresponding to an ordinary external edge is
    // bounded by |b|*||w||_1/m. For a vertex use Cauchy on its linear
    // gradient f (put zero into coordinate zero) and w. The area of
    // the two extra ternary vectors is <=8, so ||f wedge w|| <= 16*m
    // is sufficient. A failing candidate is not used as a certificate.
    function goodGradient(f) {
        let h=0,q=0
        for (let j=1;j<8;j++) {
            h+=f[j]*f[j]
            q+=f[j]*w[j]
        }
        return h*l2-q*q<=256*m*m
    }

    function testEnd(rows,d,x) {
        candidates++
        const h=rows[7], b=dot(h,x)
        if (!b) return 0
        if (Math.abs(b)*l1>128*m || !goodGradient(h)) return -1
        const f=[]
        for (let i=0;i<7;i++) {
            const u=rows[i], v=dot(u,x)
            for (let j=1;j<8;j++) {
                f[j]=(b*u[j]-v*h[j])/d
                insist(Number.isSafeInteger(f[j]) && Math.abs(f[j])<=4096, "cofactor")
            }
            if (!goodGradient(f)) return -1
        }
        return 1
    }

    // Under permutations of equal-weight coordinates and flips of zero-
    // weight coordinates, keep the chosen points fixed point by point.
    // Normalize free coordinates against the first chosen point. Orbits
    // are specified by the number of set bits in each class of columns
    // with equal weights and identical selected patterns.
    function branches(pool,k,rows,d) {
        const classes=new Map(), weights=[]
        const a=k ? chosen[0] : 0
        for (let j=0;j<8;j++) {
            if (!w[j] && !k) {
                weights.push(0)
                continue
            }
            let sig=w[j]
            for (const x of chosen) sig=2*sig+(((x^(w[j]?0:a))>>j)&1)
            if (!classes.has(sig)) classes.set(sig,1<<(4*classes.size))
            weights.push(classes.get(sig))
        }
        const sets=new Map()
        for (const x of pool) {
            let key=0
            for (let j=0;j<8;j++) if (((x^(w[j]?0:a))>>j)&1) key+=weights[j]
            if (!sets.has(key)) sets.set(key,[])
            sets.get(key).push(x)
        }
        const out=[]
        for (const orbit of sets.values()) {
            const x=orbit[0], step=extend(rows,d,k,forms[x])
            if (!step) continue
            let distance=0
            for (const v of chosen) for (const bit of cube[v^x]) distance+=bit
            out.push({orbit,step,score:5*distance-4*orbit.length})
        }
        return out.sort((a,b)=>a.score-b.score)
    }

    // Split on the first orbit containing a point outside the span.
    // If a whole orbit is absent, charge all its vertices to the
    // missing-point budget. Previously excluded orbits are invariant
    // under all later pointwise stabilizers.
    function search(rows,d,pool,free) {
        const k=chosen.length
        visits[k]++
        if (k===7) {
            let unresolved=false
            for (const x of pool) {
                const result=testEnd(rows,d,forms[x])
                if (result>0 && --free<0) return
                if (result<0) {
                    skipped++
                    unresolved=true
                }
            }
            // If all independent extensions are certified, avoiding them
            // would leave a set of affine dimension at most six.
            insist(!unresolved,"uncertified on "+w+" level "+c+" prefix "+chosen)
            return
        }
        for (const {orbit,step} of branches(pool,k,rows,d)) {
            const x=orbit[0]
            chosen.push(x)
            search(step[0],step[1],pool.filter(v=>v!==x),free)
            chosen.pop()
            free-=orbit.length
            if (free<0) return
            pool=pool.filter(v=>!orbit.includes(v))
        }
    }
    search(unit,1,points,points.length-38)
    return {visits,candidates,skipped}
}

function main() {
    const domainsChecked=domains()
    let leaves=0,trials=0,skipped=0
    for (const domain of domainsChecked) {
        const r=proveDomain(domain)
        leaves+=r.visits[7]
        trials+=r.candidates
        skipped+=r.skipped
    }
    insist(leaves===292892 && trials===3115845 && skipped===14, "search totals")
    console.log("non-unit normals",domainsChecked.length,"prefixes",leaves,"extensions",trials,"skipped",skipped)
}
main()

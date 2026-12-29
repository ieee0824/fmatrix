"use strict"

// K=11, affine dimension six. An external triangle supplies the
// first two edges, and an arbitrary fourth and fifth point the third.
const {insist,gcd,dot,layers,certify}=require("./slices.js")

const seq=n=>Array.from({length:n},(_,i)=>i)
const range=m=>seq(2*m+1).map(i=>i-m)
const norms=a=>a.map(Math.abs).sort((x,y)=>x-y)
const sign=x=>x.find(t=>t!==0)
const cross=(x,y)=>seq(3).map(i=>x[(i+1)%3]*y[(i+2)%3]-x[(i+2)%3]*y[(i+1)%3])
const add=(x,y)=>x.map((a,i)=>a+y[i])
const neg=x=>x.map(a=>-a)
function cart(values,n) {
    if (!n) return [[]]
    return cart(values,n-1).flatMap(t=>values.map(x=>[...t,x]))
}
function* choose(a,n,repeat=false,start=0) {
    if (!n) { yield []; return }
    for (let j=start;j<a.length;j++) {
        for (const tail of choose(a,n-1,repeat,j+(repeat?0:1))) yield [a[j],...tail]
    }
}

const edges=m=>cart(range(m),3).filter(([a,b])=>Math.abs(a-b)<=m)
const E=edges(1)
const unit=t=>t.every(x=>Math.abs(x)<=1) && Math.abs(t[0]-t[1])<=1
const vertices=cart([0,1],6)
function relation(x,y) {
    const w=cross(x,y)
    if (w.includes(0)) return null // parallel case, handled with 7+4
    const d=w.reduce(gcd,0)
    return w.map(t=>t/d)
}

function bounds(r) {
    let maxCoord=0, endpoint=0
    for (const f of edges(r)) for (const g of edges(2)) {
        const w=relation(f,g)
        if (!w) continue
        const [a,b,c]=w
        const p=Math.max(Math.abs(a),Math.abs(b),Math.abs(a+b))
        maxCoord=Math.max(maxCoord,p+Math.abs(c))
        endpoint=Math.max(endpoint,p,Math.abs(c))
    }
    insist(maxCoord===[9,14,19][r-2] && endpoint===[6,12,14][r-2],"exterior coefficients")
    return {r,maxCoord,endpoint}
}

function det(rows) {
    if (rows.length===1) return rows[0][0]
    return rows[0].reduce((s,x,i)=>x?s+(i%2?-x:x)*det(
        rows.slice(1).map(row=>row.filter((_,j)=>j!==i))):s,0)
}
function minors() {
    // Flip coordinates to put any particular vertex at zero.
    // Four nonzero binary rows determine the signed cofactor vector.
    let count=0
    for (const rows of choose(cart([0,1],5).slice(1),4)) {
        const v=seq(5).map(i=>(i%2?-1:1)*det(rows.map(row=>row.filter((_,j)=>j!==i))))
        const l1=v.reduce((s,x)=>s+Math.abs(x),0)
        const sum=v.reduce((s,x)=>s+x,0)
        insist(l1<=9 && Math.max(...norms(v))<=3,"cofactors")
        insist((l1+Math.abs(sum))/2<=5,"simplex determinant")
        count++
    }
    insist(count===31465,"minor count")
}

function canonical(block) {
    const asc=block.slice().sort((a,b)=>a-b)
    const rev=neg(asc).reverse()
    return asc.join()<rev.join()?asc:rev
}

// The r supported axes sum to a constant. Keep the full unscaled
// coordinate target, since its magnitude matters for the cofactors.
// One supported coordinate will be removed by the projection.
function targets(r) {
    const seen=new Set(),out=new Map()
    const opts=new Map()
    function allowed(w,g) {
        const key=w.join()+"|"+g.join()
        if (opts.has(key)) return opts.get(key)
        const values=t=>[...new Set(t.map(q=>Math.abs(dot(w,q))).filter(Boolean))]
        const all=values(E)
        const fit=values(E.filter(t=>unit(add(g,t))))
        const info={all,fit}
        opts.set(key,info)
        return info
    }
    const residuals=edges(2).filter(t=>sign(t)>0)
    for (const rows of choose(E,r,true)) {
        const f=rows.reduce(add,[0,0,0])
        // Rebase and order the first triangle by supported weight,
        // then orient the third edge independently.
        if (f[0]<0 || f[0]>f[1] || f[2]<0) continue
        for (const g of residuals) {
            const w=relation(f,g)
            if (!w) continue
            const vals=rows.map(t=>dot(w,t))
            if (vals.includes(0)) continue // five-cube tree
            const z=canonical(vals)
            const {all,fit}=allowed(w,g)
            // If g is not an edge row, one copy or complement must
            // have been subtracted from an actual edge row.
            const requireFree=!(unit(g)||rows.some(t=>unit(add(g,t))||unit(add(g,neg(t)))))
            const key=z.join()+"|"+norms(all).join()+"|"+(requireFree?norms(fit).join():"*")
            if (seen.has(key)) continue
            seen.add(key)
            for (const free of choose(all,7-r,true)) {
                if (requireFree && !free.some(x=>fit.includes(x))) continue
                const target=z.concat(norms(free))
                out.set(target.join(),target.slice(1))
            }
        }
    }
    return [...out.values()]
}

function check(r,Z,coef,limit) {
    const D=vertices.filter(v=>{
        const sum=v.slice(0,r-1).reduce((a,b)=>a+b,0)
        return sum===(r>>1) || sum===(r>>1)-1
    })
    insist(D.length===(r===2?64:48),"domain")
    const R=cart(range(coef),6).filter(n=>sign(n)>0 && n.reduce(gcd,0)===1)
    const L=layers(D,R,6)
    const stats={r,targets:Z.length,coef,layers:L.length,nodes:0}
    const left=Z.filter(z=>{
        const mask=z.reduce((m,_,i)=>{
            const [a,b,c]=norms(z.filter((_,j)=>i!==j)).reverse()
            return 3*(a+b+c)<=128 ? m|(1<<i):m
        },0)
        return !mask || !certify(D,L,z,limit,stats,6,mask)
    })
    console.log(JSON.stringify({...stats,left:left.length}))
    return left
}

function main() {
    minors()
    for (const r of [2,3,4]) {
        console.log(JSON.stringify(bounds(r)))
        // With r=2 the visible domain is a full cube. Test every
        // primitive absolute direction with each entry in 1..9.
        // Even before division 3*(a+b+c) is at most 81 in this case.
        const Z=r===2 ? [...choose(seq(9).map(x=>x+1),6,true)].filter(z=>z.reduce(gcd,0)===1)
                      : targets(r)
        insist(Z.length===[2890,11112,28745][r-2],"direction count")
        const left=check(r,Z,1,30000)
        if (left.length) insist(!check(r,left,2,Infinity).length,"unresolved six-plane")
    }
}
main()

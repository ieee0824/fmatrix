// Exact finite controls for the fixed Linear28 slopes. No timing or I/O.
"use strict"
function check(ok, message) { if (!ok) throw Error(message) }
const s8 = x => (x << 24) >> 24
const sum = (a,b) => a.reduce((s,v,i) => s+v*b[i],0)
const coefficients = [1,-3,9,28,84]
const G = [1,3,9,27,82].map(m => coefficients.map(u => s8(m*u)))
const trits = Array.from({length:243}, (_,i) =>
  Array.from({length:5}, (_,j) => Math.floor(i/3**j)%3-1))
const weight = t => t.filter(Boolean).length
const support = t => t.reduce((v,x,i) => v | ((x!==0)<<i), 0)
const count = x => {let n=0; for(;x;x&=x-1)n++; return n}
const safe = t => G.every(row => s8(sum(row,t)) === sum(row,t))
const sign = [1,-1,-1,-1,-1]
const orders = [
  [0,1,2,3,4],
  [3,0,1,4,2],
  [4,3,1,0,2],
  [0,3,1,2,4],
  [4,2,0,3,1],
  [0,4,1,3,2],
  [3,4,1,2,0],
  [4,1,0,2,3],
  [2,1,4,0,3],
  [3,1,2,4,0],
  [4,0,1,2,3],
]
function change(p, mask) {
  return p.map((u,j) => sign[j]*sign[u]*(mask>>u&1 ? -1:1)*(u+1))
}
function apply(t,p) {
  return p.map(v => Math.sign(v)*t[Math.abs(v)-1])
}
const small = orders.flatMap(p => Array.from({length:16},(_,i)=>change(p,i)))
check(small[0].join()==="1,2,3,4,5","identity")
check(new Set(small.map(p=>p.join())).size===176,"orientation count")
for (const p of orders) check(p.slice().sort().join()==="0,1,2,3,4","permutation")

// Derive the four forbidden supports and verify their common sign rule.
const missed = trits.filter(t=>!safe(t))
const triples = missed.filter(t=>weight(t)===3)
const bad3 = [19,21,22,26] // 014,024,124,134, in bit-mask order
check(missed.every(t=>weight(t)>=3) && missed.length===37 && triples.length===8, "alphabet")
for (const t of trits.filter(t=>weight(t)===3)) {
  const compatible = [1,-1].some(z=>t.every((v,j)=>!v || v===z*sign[j]))
  check(!safe(t)===(bad3.includes(support(t)) && compatible), "forbidden triple")
}
const universe = Array.from({length:32},(_,i)=>i).filter(t=>count(t)===3)
const family = orders.map(p=>bad3.map(mask=>p.reduce((s,v,j)=>s|(((mask>>j)&1)<<v),0)))
let supportChecks=0
for (let i=0;i<10;i++) for(let j=0;j<i;j++) for(let k=0;k<j;k++) {
  const target=[universe[i],universe[j],universe[k]]
  check(family.some(F=>target.every(x=>!F.includes(x))), "three supports")
  supportChecks++
}
check(supportChecks===120,"support count")
for (const t of trits.filter(t=>weight(t)===3)){
  let active=0
  for(let q=0;q<16;q++){
    const signs=change(orders[0],q)
    const present=apply(t,signs)
    active+=Number([1,-1].some(z=>present.every((x,j)=>!x||x===z*sign[j])))
  }
  check(active===4, "assignment multiplicity")
}

// A nontrivial column has weight at least 3. Precompute which of
// the 176 headers work. Every pair of trivial or repeated columns
// is already handled when all four distinct nontrivial columns work.
const relevant = trits.filter(t=>weight(t)>=3)
const ok = relevant.map(t=>{
  const mask=new Uint32Array(6)
  small.forEach((basis,i)=>{
    if (safe(apply(t,basis))) mask[i>>5]|=1<<(i&31)
  })
  return mask
})
let four=0
for(let i=0;i<ok.length;i++) for(let j=0;j<i;j++)
  for(let k=0;k<j;k++) for(let l=0;l<k;l++){
    let hit=0
    for(let w=0;w<6&&!hit;w++) hit=ok[i][w]&ok[j][w]&ok[k][w]&ok[l][w]
    check(hit!==0,"four columns")
    four++
  }
check(four===54870480,"quadruple count")

// The obstructions are checked under all 5!*2^5 signed permutations.
function permutations(a) {
  return a.length ? a.flatMap(x=>permutations(a.filter(y=>y!==x)).map(p=>[x,...p])) : [[]]
}
const all = permutations([0,1,2,3,4]).flatMap(p =>
  Array.from({length:32},(_,mask)=>change(p,mask)))
const supportCover = [7,11,19,28] // 012,013,014,234
const sixteen = trits.filter(t=>supportCover.includes(support(t)) && t.find(Boolean)===1)
const five = [[-1,-1,-1,-1,1],[1,1,1,-1,1],[1,-1,-1,1,1],[-1,1,-1,1,1],[-1,-1,1,1,1]]
for(const example of [five,sixteen]){
  for(const p of all) check(example.some(t=>!safe(apply(t,p))), "obstruction")
}
check(sixteen.length===16 && all.length===3840, "sharpness")
console.log({headers:small.length,supportChecks,four,blocked:[five.length,sixteen.length],
             allSigned:all.length})

// Exploratory synthetic eligibility counts, independent of product timing.
// No adjustment of the 176 headers to the pseudorandom samples.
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


function permutations(a) {
  return a.length ? a.flatMap(x=>permutations(a.filter(y=>y!==x)).map(p=>[x,...p])) : [[]]
}
const original = permutations([0,1,2,3,4])
const prior = Array.from({length:64},(_,j)=>{
  const i=(37*j)%3840
  return original[i>>5].map((x,k)=>(1+x)*(i>>k&1?-1:1))
})
const all = original.flatMap(p=>Array.from({length:32},(_,q)=>change(p,q)))
function chooser(set) {
  const words=Math.ceil(set.length/32)
  const last=~((1<<(set.length%32))-1)
  const veto=trits.map(t=>{
    const v=new Int32Array(words)
    set.forEach((p,j)=>{ if(!safe(apply(t,p)))v[j>>5]|=1<<(j&31) })
    return v
  })
  return ids=>{
    for (let i=0;i<words;i++){
      let b=i===words-1&&set.length%32?last:0
      for (const x of ids){
        b|=veto[x][i]
        if (b===-1) break
      }
      if (b!==-1)return 32*i+31-Math.clz32((~b)&(b+1))
    }
    return -1
  }
}
const pilot=chooser(prior), choose=chooser(small), oracle=chooser(all)
let state=0x3717493
const rnd=()=>{state^=state<<13;state^=state>>>17;state^=state<<5;return (state>>>0)/4294967296}
const sparse=[3,4,5].map(m=>trits.flatMap((t,i)=>t.filter(x=>x).length===m?[i]:[]))
function panel(q,K){
 // Skip words of weight 0, 1 and 2, which cannot veto a basis.
 const p3=10*q**3*(1-q)**2,p4=5*q**4*(1-q),p5=q**5,total=p3+p4+p5
 let a=[]
 for(let j=-1;(j+=1+Math.floor(Math.log1p(-rnd())/Math.log1p(-total)))<K;){
  let x=rnd()*total,d=x<p3?0:x<p3+p4?1:2
  a.push(sparse[d][Math.floor(rnd()*sparse[d].length)])
 }
 return a
}

const header="density,k,trials,identity,pilot64,orient176,all3840,shared176"
const stats=[header]
for (const [q,K,n] of [[.1,2048,5000],[.1,4096,1000],[.05,16384,1000],[.2,256,1000],[.2,512,1000],[.3,128,1000]]){
  let base=0,first=0,both=0,any=0,shared=0
  for(let j=0;j<n;j++){
    const a=panel(q,K),b=panel(q,K)
    const x=choose(a),y=choose(b)
    if(x===0&&y===0)base++
    if(pilot(a)>=0&&pilot(b)>=0)first++
    if(x>=0&&y>=0)both++
    if(oracle(a)>=0&&oracle(b)>=0)any++
    if(choose(a.concat(b))>=0)shared++
  }
  check(any>=Math.max(both,first)&&Math.min(shared,first)>=base&&both>=shared,"containment")
  stats.push([q,K,n,base,first,both,any,shared].join(","))
}
console.log(stats.join("\n"))

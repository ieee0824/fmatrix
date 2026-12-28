"use strict";

// Signed inputs with zero biases. One of two disjoint exception sets
// can request a correction. No support bits are needed to recover the set.
const a=[1,3,9,27,83];
const G=[
  [ 1, 3,  9, 28, 86],
  [ 3, 9, 27, 84,  2],
  [ 9,27, 81, -4,  6],
  [27,81,-13,-12, 18],
  [83,-7,-21, 20,-30]
];
const H=[
  [ 1,-1, 1, 0, 3],
  [-1, 1, 0, 3,-1],
  [ 0, 0, 3,-1, 0],
  [ 0, 3,-1, 0, 0],
  [ 3,-1, 0, 0, 0]
];
const s8=x=>((x+128)&255)-128;
const dot=(r,t)=>r.reduce((s,w,j)=>s+w*t[j],0);
const product=(M,t)=>M.map(row=>dot(row,t));
const same=(x,y)=>x.every((u,j)=>u===y[j]);
const check=(b,s)=>{ if (!b) throw Error(s); };
const uAbs=new Set([17,57,60,63,66,69,94,97]);
const vAbs=new Set([42,44,53,72]);
function correction(x) {
  const b=Math.abs(x), s=Math.sign(x);
  return [uAbs.has(b) ? (b===17 ? s : -s) : 0,
          vAbs.has(b) ? (b===42 ? -s : s) : 0];
}

function encode(t) {
  const z=product(G,t);
  const u=Math.floor((z[4]+128)/256), v=Math.floor((z[3]+128)/256);
  const x=z[0]-9*v;
  check(x===s8(x), "signed-byte range");
  check(Math.abs(u)+Math.abs(v)<=1, "overlapping exceptions");
  check(same([u,v],correction(x)), "correction table");
  return x;
}
function decode(P,U,V) {
  const z=product(H,P);
  check(z.every(w=>w%256===0), "nonintegral output");
  const t=z.map(w=>w/256);
  t[0]+=3*U;
  t[1]+=3*V-U;
  return t;
}
for (let i=0;i<5;++i) for (let j=0;j<5;++j) {
  check(dot(H[i],G.map(row=>row[j]))===(i===j ? 256 : 0), "inverse");
}
const original=new Map(), counts=[0,0,0,0,0,0], misses=counts.slice();
let nU=0,nV=0;
for (let k=0;k<243;++k) {
  const t=a.map((_,j)=>Math.floor(k/3**j)%3-1);
  const x=encode(t);
  check(!original.has(x), "collision");
  original.set(x,t);
  const [u,v]=correction(x), p=a.map(b=>s8(b*x));
  check(same(t,decode(p,u,v)), "decoding");
  const weight=t.filter(w=>w!==0).length;
  ++counts[weight];
  if (!same(t,decode(p,0,0))) ++misses[weight];
  nU+=Math.abs(u);
  nV+=Math.abs(v);
}
check(nU===16 && nV===8, "correction counts");
check(same(misses,[0,0,0,4,14,6]), "weight histogram");

// Test every code against every signed INT8 value, then a long accumulation.
const sum=a.map(()=>0), answer=sum.slice();
let U=0,V=0,tests=0;
for (const [x,t] of original) {
  const p=a.map(b=>s8(b*x)), [u,v]=correction(x);
  for (let r=-128;r<=127;++r) {
    const y=decode(p.map(w=>w*r),u*r,v*r);
    check(same(y,t.map(w=>w*r)), "weighted decoding");
    ++tests;
  }
  const r=s8(83*x+47);
  for (let i=0;i<5;++i) {
    sum[i]+=p[i]*r;
    answer[i]+=t[i]*r;
  }
  U+=u*r;
  V+=v*r;
}
check(same(decode(sum,U,V),answer), "accumulated dot product");


// Flip rows 3 and 4 (one-based) so only projections 2,3,4 must
// distinguish groups. No negation is applied to the right INT8.
const flip=t=>t.map((w,i)=>i===2||i===3?-w:w);
const fits=t=>product(G,t).every(w=>w===s8(w));
const forced0=[], forced1=[], flexible=[];
for (const t of original.values()) {
  const plain=fits(t), other=fits(flip(t));
  check(plain || other, "two-group coverage");
  if (plain && other) flexible.push(t);
  else if (plain) forced0.push(t);
  else forced1.push(t);
}
check(forced0.length===24 && forced1.length===24 && flexible.length===195, "orientations");

// Choose an aligned boundary if any is feasible. Store one membership
// bit per original position. The stable permutation is given by these bits.
function pack(columns,d) {
  const K=columns.length;
  const bits=new Uint8Array(Math.ceil(K/8));
  const flags=columns.map(t=>fits(t) ? (fits(flip(t)) ? -1 : 0) : 1);
  const f=flags.filter(v=>v===1).length, g=flags.filter(v=>v===0).length;
  const aligned=Math.ceil(f/d)*d;
  const b=aligned<=K-g ? aligned : f;
  let extra=b-f;
  for(let j=0;j<K;++j) {
    if(flags[j]<0) {
      flags[j]=Number(extra>0);
      if(extra>0)--extra;
    }
    if(flags[j])bits[j>>3]|=1<<(j&7);
  }
  const indices=[[],[]];
  for(let j=0;j<K;++j)indices[(bits[j>>3]>>(j&7))&1].push(j);
  const order=indices[1].concat(indices[0]);
  const bytes=order.map((j,i)=>encode(i<b ? flip(columns[j]) : columns[j]));
  for(const x of bytes)check(same(correction(x),[0,0]),"unresolved exception");
  return {bits,b,bytes,order};
}

// Scalar model of one right column (16 reduction positions per SDOT)
// or four right columns (4 reduction positions per lane of a lane SDOT).
// 'issued' counts vector instructions in the model, not elapsed time.
function twoGroup(columns,right) {
  const n=right.length, d=n===1 ? 16 : 4, K=columns.length;
  const {bits,b,bytes,order}=pack(columns,d);
  const A=right.map(()=>a.map(()=>0)), B=right.map(()=>a.map(()=>0));
  let issued=0;
  for(let start=0;start<K;start+=d) {
    const stop=Math.min(K,start+d);
    const mixed=start<b && b<stop;
    issued+=mixed ? 8 : 5;
    for(let j=start;j<stop;++j) {
      const p=a.map(b0=>s8(b0*bytes[j]));
      for(let q=0;q<n;++q) {
        const w=right[q][order[j]];
        for(let i=0;i<5;++i) {
          const useB=j<b && i>=1 && i<=3;
          const target=useB ? B[q] : A[q];
          target[i]+=p[i]*w;
        }
      }
    }
  }
  for(let q=0;q<n;++q) {
    const P=A[q].map((v,i)=>v+B[q][i]);
    const D=A[q].map((v,i)=>v-B[q][i]);
    const y=H.map((row,i)=>dot(row,i===2||i===3 ? D : P)/256);
    const expected=a.map((_,i)=>columns.reduce((s,t,j)=>s+t[i]*right[q][j],0));
    check(same(y,expected),"two-group result");
  }
  const M=Number(b>0 && b<K && b%d!==0);
  check(issued===5*Math.ceil(K/d)+3*M,"SDOT model");
  return {K,n,d,b,bytes:bytes.length+bits.length,issued,reference:6*Math.ceil(K/d)};
}

let state=76231;
function next() {
  state^=state<<13;
  state^=state>>>17;
  state^=state<<5;
  return state>>>0;
}
let trials=0;
const examples=[];
for(const K of [1,2,3,4,5,7,8,9,15,16,17,31,32,33,64,95,96,97,255,320,321]) {
  for(const n of [1,4]) {
    for(const mode of ["random","one","all","forced","flex"]) {
      const input=Array.from({length:K},(_,i)=>{
        const choices=mode==="random" ? [...original.values()] :
          mode==="one" ? (i===0 ? forced1 : forced0) :
          mode==="all" ? forced1 :
          mode==="forced" ? (i%2 ? forced0 : forced1) : flexible;
        return choices[next()%choices.length];
      });
      const W=Array.from({length:n},()=>input.map((_,j)=>j===0?-128:j===1?127:s8(next())));
      const row=twoGroup(input,W);
      ++trials;
      if(mode==="one" && (K===96||K===320))examples.push(row);
    }
  }
}
const report=typeof text==="function" ? text : x=>console.log(JSON.stringify(x));
report({labels:original.size,affine:original.size-nU-nV,nU,nV,counts,misses,tests,answer});
report({forced0:forced0.length,forced1:forced1.length,flexible:flexible.length,trials,examples});
report("PASS: 219 affine labels, 24 sparse corrections, and exact two-group products.");

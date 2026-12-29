"use strict";

// All blocks containing <=9 columns of five signed trits admit one header.
// A high nibble picks a permutation below; low 4 bits flip the first 4
// output rows after permutation. Row indices start at zero.
const permutations=[
  [0,1,2,3,4],
  [0,3,2,1,4],
  [0,2,4,1,3],
  [1,0,2,3,4],
  [1,3,0,4,2],
  [1,4,3,2,0],
  [1,2,0,4,3],
  [3,4,0,1,2],
  [3,4,1,2,0],
  [3,2,1,0,4],
  [4,0,2,3,1],
  [4,1,0,2,3],
  [4,2,3,1,0],
  [2,0,1,3,4],
  [2,1,0,3,4],
  [2,4,0,1,3]
];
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
const a=[1,3,9,27,83];
const dot=(r,t)=>r.reduce((s,w,j)=>s+w*t[j],0);
const multiply=(M,t)=>M.map(row=>dot(row,t));
const s8=x=>((x+128)&255)-128;
const check=(b,s)=>{if(!b)throw Error(s)};
const same=(x,y)=>x.every((w,j)=>w===y[j]);
const report=x=>console.log(JSON.stringify(x));
const trits=Array.from({length:243},(_,k)=>a.map((_,j)=>Math.floor(k/3**j)%3-1));
const valid=t=>multiply(G,t).every(x=>x===s8(x));
const transform=(header,t)=>permutations[header>>4].map((j,i)=>
  (header&(1<<i)) && i<4 ? -t[j] : t[j]);
function inverse(header,y) {
  const out=[];
  permutations[header>>4].forEach((j,i)=>{
    out[j]=(header&(1<<i)) && i<4 ? -y[i] : y[i];
  });
  return out;
}

check(permutations.length===16 && permutations.every(p=>p.slice().sort().join("")==="01234"),"permutations");
check(trits.filter(valid).length===219,"support");
for(const t of trits)check(valid(t)===valid(t.map(x=>-x)),"opposite labels");
for(let h=0;h<256;++h) {
  let n=0;
  for(const t of trits) {
    const u=transform(h,t);
    if(!valid(u))continue;
    ++n;
    const x=dot(G[0],u),p=a.map(b=>s8(b*x));
    const y=multiply(H,p).map(z=>z/256);
    check(same(inverse(h,y),t),"decoding");
  }
  check(n===219,"header support");
}

// Ignore zero and keep one of each antipodal pair. A header fails if
// at least one selected input label is outside its affine support.
const labels=trits.filter(t=>t.find(x=>x!==0)===1);
const failed=Array.from({length:256},()=>[]);
const masks=labels.map((t,i)=>{
  const m=new Uint32Array(8);
  for(let h=0;h<256;++h)if(!valid(transform(h,t))){
    m[h>>>5]|=1<<(h&31);
    failed[h].push(i);
  }
  return m;
});
check(failed.every(r=>r.length===12),"12 bad antipodal pairs per header");
function pop(x) {
  x-=(x>>>1)&0x55555555;
  x=(x&0x33333333)+((x>>>2)&0x33333333);
  return (((x+(x>>>4))&0x0f0f0f0f)*0x01010101)>>>24;
}

// Search for <=9 labels whose bad-header sets cover every header.
// Each branch picks one label that rules out an as-yet-uncovered header.
// Earlier alternatives for the same branch point may then be excluded.
function proveCoverage(k) {
  const blocked=new Uint8Array(labels.length);
  const residual=Array.from({length:k+1},()=>new Uint32Array(8));
  const scores=new Int32Array(labels.length);
  const visited=Array(k+1).fill(0);
  residual[0].fill(~0);
  function branch(depth) {
    ++visited[depth];
    const R=residual[depth], left=k-depth;
    let n=0, best=0;
    for(let x of R)n+=pop(x);
    if(!n)throw Error("a block defeats all headers");
    if(!left)return;
    for(let i=0;i<labels.length;++i) {
      let s=0;
      if(!blocked[i])for(let j=0;j<8;++j)s+=pop(R[j]&masks[i][j]);
      scores[i]=s;
      if(s>best)best=s;
    }
    if(left*best<n)return;

    // Any label in a solution must hit at least n-(left-1)*best headers.
    const threshold=Math.max(1,n-(left-1)*best);
    let pivot=-1, fewest=13;
    for(let h=0;h<256;++h) {
      if(!(R[h>>>5]&(1<<(h&31))))continue;
      let count=0;
      for(const id of failed[h])if(scores[id]>=threshold)++count;
      if(!count)return;
      if(count<fewest){pivot=h;fewest=count}
    }
    const list=failed[pivot].filter(id=>scores[id]>=threshold);
    list.sort((p,q)=>scores[q]-scores[p]);
    for(const id of list) {
      blocked[id]=1;
      for(let j=0;j<8;++j)residual[depth+1][j]=R[j]&~masks[id][j];
      branch(depth+1);
    }
    for(const id of list)blocked[id]=0;
  }
  branch(0);
  return visited;
}
const nodes=proveCoverage(9);
report({nodes,total:nodes.reduce((s,n)=>s+n,0)});

// A direct encoder carrying one byte of metadata and no exception stream.
function encode(block) {
  check(block.length<=9,"length");
  for(let h=0;h<256;++h) {
    const t=block.map(col=>transform(h,col));
    if(!t.every(valid))continue;
    return {header:h,bytes:t.map(u=>dot(G[0],u))};
  }
  throw Error("no header");
}
function weighted(encoded,right) {
  const p=a.map(b=>encoded.bytes.reduce((s,x,j)=>s+s8(b*x)*right[j],0));
  const y=multiply(H,p);
  check(y.every(w=>w%256===0),"division");
  return inverse(encoded.header,y.map(w=>w/256));
}
let cases=0,random=7319;
function next() {
  random^=random<<13;
  random^=random>>>17;
  random^=random<<5;
  return random>>>0;
}
for(let iteration=0;iteration<256;++iteration) {
  const block=Array.from({length:9},()=>trits[next()%243]);
  const encoded=encode(block);
  for(let l=0;l<4;++l) {
    const right=block.map((_,j)=>j===0?-128:j===1?127:s8(next()));
    const direct=a.map((_,i)=>block.reduce((s,v,j)=>s+v[i]*right[j],0));
    check(same(weighted(encoded,right),direct),"weighted product");
    ++cases;
  }
}
report({cases});

// At 10 columns even all 120 permutations times all 32 sign choices fail.
const witness=[
  [1,-1,-1,-1,-1], [1,-1,-1, 1,-1], [1,-1, 1,-1, 1],
  [1,-1, 1, 1,-1], [1,-1,-1,-1, 1], [1,-1, 1, 1, 1],
  [1, 1, 1,-1,-1], [1, 1,-1,-1,-1], [1, 1, 1,-1, 1],
  [1, 1, 1, 1,-1]
];
function allOrders(v) {
  if(!v.length)return [[]];
  return v.flatMap((x,i)=>allOrders(v.filter((_,j)=>i!==j)).map(q=>[x,...q]));
}
let tested=0;
for(const p of allOrders([0,1,2,3,4]))for(let s=0;s<32;++s){
  ++tested;
  check(witness.some(t=>!valid(p.map((j,i)=>s&(1<<i)?-t[j]:t[j]))),"10-column witness");
}
check(tested===3840,"all signed permutations");
report({tested});
report("PASS: 256 headers cover every block of nine columns; ten can fail even with all signed permutations.");

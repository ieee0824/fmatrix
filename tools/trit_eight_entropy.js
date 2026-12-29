'use strict';
// K=8. Numerical and finite portions of the proof.
const assert = (ok,msg='check failed') => { if (!ok) throw new Error(msg); };
const weights = [1,3,9,14,18], n=243;
assert(weights.reduce((v,w)=>v+w*w,0)===611);
const Y=[], X=[], count=Array(91).fill(0);
for (let i=0;i<n;i++) {
  let u=i, s=45;
  X[i]=weights.map(b=>{const t=u%3;u=Math.floor(u/3);s+=b*(t-1);return t;});
  Y[i]=s; count[s]++;
}
assert(Math.max(...count)===5);
const f=count.map(c=>[0,0,-69,-110,-139,-161][c]);
const F=Y.map(y=>f[y]), total=F.reduce((r,x)=>r+x,0);
const marginal=Array.from({length:5},()=>Array(3).fill(0));
const pair=Array.from({length:25},()=>Array(9).fill(0));
for (let u=0;u<n;u++) for(let i=0;i<5;i++){
  marginal[i][X[u][i]]+=F[u];
  for(let j=0;j<i;j++)pair[i*5+j][3*X[u][i]+X[u][j]]+=F[u];
}
const prob=[], hist=Array(91).fill(0), scale=500*n*n;
for (let u=0;u<n;u++){
  let v=n*F[u]-6*total;
  for(let i=0;i<5;i++){
    v+=9*marginal[i][X[u][i]];
    for(let j=0;j<i;j++) v-=9*pair[i*5+j][3*X[u][i]+X[u][j]];
  }
  prob[u]=500*n+7*v;
  assert(prob[u]>0,'negative mass');
  hist[Y[u]]+=prob[u];
}
assert(prob.reduce((a,b)=>a+b,0)===scale);
for(let i=0;i<5;i++)for(let j=0;j<i;j++){
  const row=Array(9).fill(0);
  for(let u=0;u<n;u++)row[3*X[u][i]+X[u][j]]+=prob[u];
  assert(row.every(c=>9*c===scale),'pair independence');
}
// Certified bounds for ln(a/b), a>=b>0. Remove powers of 2.
// ln(r)=2 sum_{j>=0} t^(2j+1)/(2j+1), 0<=t<=1/3.
const L=10n**15n;
function small(a,b){
  assert(b<=a&&a<=2n*b);
  const x=a-b,y=a+b;
  let v=0n;
  for(let j=1n;j<=39n;j+=2n) v+=2n*L*x**j/(j*y**j);
  assert(3n*L<41n*3n**41n); // scaled remainder < 1
  return [v,v+21n];
}
const log2=small(2n,1n);
function log(a,b=1n){
  a=BigInt(a); b=BigInt(b);
  assert(a>=b&&b>0n);
  let k=0n;
  while(a>=2n*b){b*=2n;k++;}
  const [lo,hi]=small(a,b);
  return [lo+k*log2[0],hi+k*log2[1]];
}
const Hlo=hist.reduce((s,p)=>s+(p?BigInt(p)*log(scale,p)[0]:0n),0n)/BigInt(scale);
const H=hist.reduce((s,p)=>p?s-p/scale*Math.log2(p/scale):s,0);
for(let [width,choices] of [[3,6],[4,7]]){
  const V4=4*(6062*611+5462)+(width*255)**2;
  const lower=10n*Hlo+log(choices)[0];
  const upper=5n*log(2*22*68*V4,4*7*25)[1]-64n*log2[0];
  assert(lower>upper,'entropy');
  console.log({width,choices,H,lower:Number(lower)/Number(log2[1]),upper:Number(upper)/Number(log2[0])});
}
// The fully affine rank-10 case uses the earlier 118-row test.
let support=new Set([0]);
for(const w of [1,3,9,20,27,27])support=new Set([...support].flatMap(s=>[s-w,s,s+w]));
assert(support.size===175);
assert((255n*87n+1n)**2n*87n**7n < 175n**10n);
assert(256n**4n<6062n*12n*59049n && 256**2<12*5462);

// Coordinates in the (a,b) basis scaled by four. No approximate comparisons.
const add=(v,w)=>[v[0]+w[0],v[1]+w[1]], sub=(v,w)=>[v[0]-w[0],v[1]-w[1]];
const twice=v=>add(v,v),half=v=>v.map(q=>q/2);
const det=(v,w)=>v[0]*w[1]-v[1]*w[0], key=v=>v.join(' ');
const uniq=U=>[...new Map(U.map(v=>[key(v),v])).values()];
const has=(U,v)=>U.some(w=>key(v)===key(w));
const setKey=U=>uniq(U).map(key).sort().join('/');
const zero=[0,0],a=[4,0],b=[0,4];
function diagrams(A){
  // X=a(x), Y=a(y), C=a(x+y), D=a(x-y) with disjoint supports.
  // Every extra member r of T112 has a mirror s with r+s=2X+C+D.
  const base=uniq(A.concat(A.map(twice))), factors=[zero];
  if(base.length<6)for(const C of A)for(const D of A)for(const X of A){
    const e=add(add(C,D),twice(X));
    factors.push(half(e),...base.map(t=>sub(e,t)));
  }
  const rows=new Map();
  for(const r of uniq(factors)){
    const V=uniq(base.concat([r]));
    for(const C of A)for(const D of A)for(const X of A)for(const Y of A){
      const e=add(C,D),f=add(X,Y);
      for(const s1 of V){
        const l=sub(s1,twice(X));
        if(!has(V,sub(e,l)))continue;
        for(const s2 of V){
          const m=sub(s2,twice(Y));
          if(!has(V,sub(e,m)))continue;
          // p=g(x)+g(y)-g(x+y), q=g(x)+g(-y)-g(x-y).
          const p=half(sub(sub(D,l),m)),q=sub(sub(Y,p),l);
          const pp=add(p,C),pm=sub(f,p),qp=add(q,D),qm=sub(f,q);
          const T=uniq([pp,pm,qp,qm]);
          const rem=T.filter(t=>!has(A,t));
          if(rem.length>5-A.length)continue;
          // E: zero-true directions available in two positions in this diagram.
          const E=[l,m,sub(sub(e,l),twice(X)),sub(sub(e,m),twice(Y))];
          const alpha=[];
          for(const [t,Z] of [[pp,C],[pm,C],[qp,D],[qm,D]]){
            // For three columns adding to zero, choose any of the three as the
            // negated sum of the other two. Unit-step bounds use only a subset.
            for(const [i,j,k] of [[X,Y,Z],[X,Z,Y],[Y,Z,X]]){
              const v=sub(t,k);
              E.push(v); alpha.push([i,v],[j,v]);
            }
          }
          assert(E.every(v=>v.every(Number.isInteger)));
          const row={rem,E:uniq(E),alpha};
          rows.set(JSON.stringify(row),row);
        }
      }
    }
  }
  // The different choices of r are deliberately merged, an overestimate.
  return [...rows.values()];
}

function checkBases(A){
  const rows=diagrams(A), groups=new Map(), seen=new Set(), ranges=new Map();
  const histogram={};
  for (const row of rows)if(row.rem.length) {
    const k=setKey(row.rem);
    if(!groups.has(k))groups.set(k,new Map());
    groups.get(k).set(setKey(row.E),row);
  }
  function process(T,E){
    const dirs=uniq(E.concat(A)).filter(v=>key(v)!==key(zero));
    const k=setKey(T), id=k+':'+setKey(dirs);
    if(seen.has(id))return;
    seen.add(id);
    if(!ranges.has(k)){
      const allowed=rows.filter(row=>row.rem.every(t=>has(T,t)));
      ranges.set(k,A.map(i=>uniq(allowed.flatMap(row=>row.alpha
        .filter(([j])=>key(i)===key(j)).flatMap(([,v])=>[v,sub(i,v)])))));
    }
    const vals=ranges.get(k);
    let best=Infinity;
    for(let i=0;i<dirs.length;i++)for(let j=0;j<i;j++){
      const b=dirs[i],c=dirs[j],D=det(b,c);
      if(!D)continue;
      const width=[];
      for(const u of [b,c]){
        let w=0;
        for(const row of vals){
          const xs=row.map(v=>det(u,v)/D);
          if(xs.some(x=>!Number.isInteger(x))){w=Infinity;break;}
          w=Math.max(w,Math.max(...xs)-Math.min(...xs));
        }
        width.push(w);
      }
      if(Math.min(...width)<=6)best=Math.min(best,Math.max(...width));
    }
    assert(best<=8,'basis: '+id);
    histogram[best]=(histogram[best]||0)+1;
  }
  // Actual union of extra T111 values in disjoint diagrams: empty, one
  // diagram witnessing the entire union, or two distinct singleton witnesses.
  process([],[]);
  const all=[...groups.values()].map(m=>[...m.values()]);
  for(let i=0;i<all.length;i++){
    for(const x of all[i])process(x.rem,x.E);
    if(A.length===3&&all[i][0].rem.length===1)
      for(let j=0;j<i;j++)if(all[j][0].rem.length===1)
        for(const x of all[i])for(const y of all[j])
          process(x.rem.concat(y.rem),x.E.concat(y.E));
  }
  console.log({A:A.length,rows:rows.length,checks:seen.size,histogram});
}
checkBases([zero,a,b]);
checkBases([zero,a,b,twice(a)]);

// Minor bounds C_r <= (3*60620/(2r))^(r/2)/256^8 and planar shortest vector.
for(const [r,num,den] of [[8n,905n,1000000n],[9n,5678n,100000n],[10n,337n,100n]])
  assert((3n*60620n)**r*den**2n<num**2n*(2n*r)**r*256n**16n);
assert(510**2*10<1613**2 && 255**2*10*100<8064**2);
assert(4*1000**2<3*1155**2);
assert(5678*1613<92*100000 && 5678*8064<46*1000000);
// Large height h>=19.1. rho^2 <= 1.687h. M <= 52.
assert(1155*905*1613 < 1687*1000000);
assert(1687*1613<53**2*1000);
assert(8064*3<127*191);
assert(8064*1687*8<127*2*49*10000);
// Small height h<19.1. Graph transform t/8. Scale squared-volume inequality by 10^14.
const lhs=(905n*1613n*191n)**2n + 2n*(5678n*1613n*100n)**2n/64n + (337n*100000n)**2n/4096n;
assert(lhs+2n < 3225n**2n*100000n**2n); // area < 32.25
assert(3225*1155<3725*1000); // rho^2 < 37.25
assert(3725<49*100 && (64+360)*3725<126**2*100 && (64+640)*3725<162**2*100);
for(let M=1;M<=91;M++){
  let s=Math.ceil(M/2),weights=[];
  for(const b of [1,5,25,125]){
    if(!s)break;
    weights.push(Math.min(b,s));
    s-=weights.at(-1);
  }
  let reach=new Set([0]);
  for(const b of weights)reach=new Set([...reach].flatMap(x=>[-2,-1,0,1,2].map(v=>x+b*v)));
  for(let i=-M;i<=M;i++)assert(reach.has(i));
  assert(s===0&&Math.max(...weights)<=126);
  if(M<=52)assert(weights.length<=3);
  const S=Math.floor(91/M);
  // Multiply every digit weight by the largest available error
  // multiple S. The one correction direction S*d is realizable.
  assert(weights.length<=4 && weights.reduce((a,b)=>a+b,0)*S<=91);
}
console.log('lattice bounds and digit ranges passed');

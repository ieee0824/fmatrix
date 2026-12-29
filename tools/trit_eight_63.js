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
          // eta is the additive defect for the odd part, theta is the four-step
          // mean after removing the constant corresponding to the signed unit.
          const eta=half(sub(pp,pm)),nu=half(sub(qp,qm)),theta=half(sub(eta,nu));
          const row={rem,E:uniq(E),alpha,Y,eta,theta};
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
      ranges.set(k,A.map(i=>({
        integer:uniq(allowed.flatMap(row=>row.alpha
          .filter(([j])=>key(i)===key(j)).flatMap(([,v])=>[v,sub(i,v)]))),
        odd:uniq(allowed.filter(q=>key(q.Y)===key(i)).map(q=>q.eta)),
        means:uniq(allowed.filter(q=>key(q.Y)===key(i)).map(q=>q.theta)),
      })));
    }
    // In the three exceptional cases both basis lengths are at most 3/4
    // of the generic bound. Each member of dirs is realized in two labels.
    const signed=v=>has(dirs,v)||has(dirs,sub(zero,v));
    const shortAB=(signed(twice(a))&&(signed(twice(b))||signed(sub(twice(b),a))))||
                  (signed(twice(b))&&signed(sub(twice(a),b)));
    const vals=ranges.get(k);
    let best=2;
    for(let i=0;i<dirs.length;i++)for(let j=0;j<i;j++){
      const v=dirs[i],w=dirs[j],D=Math.abs(det(v,w));
      if(!D)continue;
      const bounds=[];
      for(const u of [v,w]){
        const num=q=>det(u,q);
        const coords=A.map(num);
        let width=0;
        if(Math.max(...coords)-Math.min(...coords)>4*D)width=Infinity;
        for(const row of vals){
          if(row.integer.some(q=>num(q)%D!==0)){width=Infinity;break;}
          const odd=row.odd.map(num),means=row.means.map(num);
          assert(odd.length&&means.length);
          width=Math.max(width,Math.max(...odd)-Math.min(...means),Math.max(...means)-Math.min(...odd));
        }
        bounds.push(width);
      }
      const lo=Math.min(...bounds),hi=Math.max(...bounds);
      if(2*hi>9*D)continue;
      if(lo<=2*D)best=0;
      if(4*lo<=9*D&&shortAB&&setKey([v,w])===setKey([a,b]))best=Math.min(best,1);
    }
    assert(best<2,'basis: '+id);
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
// Scale all digits by S as in the base proof. At most one weight
// exceeds 63. A repeated pair with two positive weights then suffices.
for(let M=1;M<=91;M++)for(let S=1;M*S<=91;S++){
  let rem=Math.ceil(M/2);
  const digits=[];
  for(const cap of [1,5,25,125]){
    if(!rem)break;
    const b=Math.min(cap,rem);
    digits.push(b);
    rem-=b;
  }
  assert(rem===0);
  const w=digits.flatMap(b=>S*b>63?[63,S*b-63]:[S*b]);
  assert(w.every(x=>x>0&&x<=63)&&w.length<=5);
  assert(w.reduce((x,y)=>x+y,0)===S*Math.ceil(M/2));
  if(M<=52&&S===1)assert(w.length<=3);
}
// Large height >=75.6.
assert(1155*905*1613<1687*1000000);
assert(1687*1613<53**2*1000);
assert(8064*6<=64*756);
assert(8064*1687*14<64*2*169*10000);
// Small height: use s=5 in the graph and partition the range of h.
const endpoints=[0,126,256,378,504,630,756]; // ten times each height
const bounds=[[37,53,71,91,111,131],[28,40,53,68,83,99]];
// rho^2 < 1.155 * sqrt((1.46 h)^2+(130/5)^2+(3.37/25)^2).
// In three exceptional cases both lengths are at most 3/4 as large.
assert(905*1613<1460000);
assert(2n*(5678n*1613n)**2n<130n**2n*100000n**2n);
for(let t=0;t<=1;t++)for(let j=0;j<6;j++){
  const h=BigInt(endpoints[j+1]),r=BigInt(bounds[t][j]),u=BigInt(4-t);
  // Common denominator 10000, then multiply both sides by 4.
  const v=(1460n*h*u)**2n+(260000n*u)**2n+(1348n*4n)**2n;
  assert(1155n**2n*v<(r*1000n*10000n*4n)**2n,'squared graph norm');
}

// For each M and squared norm n, maximum number of signed unit steps in
// the two-digit representation, counted with the corresponding weights.
const lengths=[];
for(let M=1;M<=11;M++){
  const S=Math.ceil(M/2),w=S-1;
  const cost=Array(M+1).fill(Infinity);
  for(let x=-2;x<=2;x++)for(let y=-2;y<=2;y++){
    const k=Math.abs(x+w*y);
    if(k<=M)cost[k]=Math.min(cost[k],Math.abs(x)+w*Math.abs(y));
  }
  assert(cost.every(Number.isFinite));
  let f=Array(131).fill(-Infinity);
  f[M*M]=cost[M];
  for(let i=1;i<10;i++){
    const next=[...f];
    for(let z=0;z<=M;z++)for(let m=z*z;m<f.length;m++)
      next[m]=Math.max(next[m],f[m-z*z]+cost[z]);
    f=next;
  }
  lengths[M]=f;
}
let checked=0;
for(let t=0;t<=1;t++)for(let j=0;j<6;j++){
  const R=bounds[t][j],h=endpoints[j];
  for(let M=1;M*M<R;M++){
    const S=Math.ceil(M/2);
    for(let k=M*M;k<R;k++){
      const P=lengths[M][k];if(!Number.isFinite(P))continue;
      checked++;
      // Short coefficient: choose one of the two reflected orientations.
      // The even part has magnitude <=2S, so it suffices to bound the mean.
      if(8064*S>64*h){
        const a=4*64-(8+t)*P;
        assert(a>0 && a*a>=400*(R-k),'first correction: '+[t,j,M,k,P]);
      }
      // Long coefficient: either orientation works. It is even < 113, useful for K=7.
      if(8064*S>113*h){
        const b=2*113-9*P-4*S;
        assert(b>0 && b*b>=100*(R-k),'second correction: '+[t,j,M,k,P]);
      }
    }
  }
}
console.log({checked,integerWeightMax:63});

'use strict';
const {verify,assert,sub,twice,det,key,uniq,has,setKey,zero,a,b}=require('./trit_eight_common.js');
const [h3,h4]=verify(({A,T,rows,dirs,k,id,ranges})=>{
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
  return best;
});
assert(h3[1]===3 && !h4[1]);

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

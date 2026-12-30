'use strict';
const {verify,assert,det,key,uniq,has,sub}=require('./trit_eight_common.js');
const [h3,h4]=verify(({A,T,rows,dirs,k,id,ranges})=>{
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
  return best;
});
assert(!h3[8] && h4[8]===4);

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

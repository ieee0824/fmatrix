'use strict';
// K=9 test. No floating-point comparison decides the entropy gap.
const check = (ok, s) => { if (!ok) throw new Error(s); };
const tail = [1,3,9,20,27,27];
const sum = tail.reduce((s,x)=>s+x,0);
const ss = tail.reduce((s,x)=>s+x*x,0);
check(sum===87 && ss===1949, 'weights');
const N = 3**tail.length;
const cnt = Array(2*sum+1).fill(0);
for(let i=0; i<N; ++i) {
  let z=i, y=sum;
  for (const b of tail) {
    y += b*(z%3-1);
    z = Math.floor(z/3);
  }
  ++cnt[y];
}
const hist = Array(9).fill(0);
let prod=1n;
for (const c of cnt) {
  check(c>=1 && c<=8, 'support');
  ++hist[c];
  prod *= BigInt(c)**BigInt(c);
}
check(hist.join(',')==='0,40,14,26,14,14,26,27,14','histogram');
const A = BigInt(255*sum+1)**2n * BigInt(sum)**7n;
const B = BigInt(2*sum+1)**10n;
check(A<B, 'W span <= 9');
check(256n**4n < 6062n*12n*59049n, 'variance');
check(256**2<12*5462,'dither');
const V=6062*ss+5462+(4*255)**2/4;
check(V===12080400,'smoothed variance');
const n = BigInt(N);
// Entropy inequality using pi < 22/7 and e < 68/25.
// exp2(n * lower) = 5^n * n^(10n) / prod^10.
// exp2(n * upper) = (2*(22/7)*(68/25)*V)^(5n) / 2^(64n).
const left = 5n**n * n**(10n*n) * 2n**(64n*n) * (7n*25n)**(5n*n);
const right = prod**10n * (2n*22n*68n*BigInt(V))**(5n*n);
check(left>right,'strict entropy gap');
const H=Math.log2(N)-cnt.reduce((s,c)=>s+c*Math.log2(c),0)/N;
console.log({tail,sum,ss,hist,V,rank9Upper:String(A),answers:String(B),
  tritEntropy:H,lower:Math.log2(5)+10*H,upper:5*Math.log2(2*22*68*V/(7*25))-64,
  minIntegerRatio:String(left/right)});

// Odd branch is immediate by symmetry. In the even branch:
// With two nonzero values a,2a, T112 is exhausted by 0,a,2a,4a.
// With a single nonzero value a, both members of the mirrored pair must
// be the exceptional fourth value if either is not an integer multiple.
// Check the possible half-integer midpoint deviations (units a/2).
const odd=new Set();
for(let u=0;u<2;u++)for(let v=0;v<2;v++)for(let w=0;w<2;w++){
  // 2 * (delta/a + 2w) = u + v + 2w.
  const twiceDelta=u+v-2*w;
  if (twiceDelta%2) odd.add(twiceDelta);
}
check(odd.size===2 && odd.has(-1) && odd.has(1), 'half deviations');
// Direct centered squared-distance sums for the independent pair and each other row.
const count=59049;
function worst(samples){
  samples.sort((a,b)=>b-a);
  return samples.slice(0,count).reduce((a,b)=>a+b,0);
}
const p=Array.from({length:65536},(_,i)=>(2*(i&255)-255)**2+(2*(i>>8)-255)**2);
const pair=worst(p);
check(pair===2836477722,'planar second moment');
for(let g=1;g<=256;g*=2){
  const v=Array.from({length:65536},(_,i)=>(2*Math.floor(i/(256*g))*g+g-256)**2);
  check(worst(v)<4*count*6056,'projection variance');
}
check(pair+8*4*count*6056<4*count*60480,'trace');
// C = (3*60480/18)^(9/2)/256^8.
const c2 = (3n*60480n)**9n, den = 18n**9n * 256n**16n;
check(c2*100000n**2n<5620n**2n*den, 'C < 0.05620');
check(c2*510n**2n*10n<91n**2n*den, 'M <= 90');
check(c2*255n**2n*10n*10n**2n<454n**2n*den, 'base correction < 45.4');
let cases=0,maxUsed=0;
for (let M=1; M<=90; ++M) {
  let remaining=Math.ceil(M/2);
  const weights=[];
  for (const v of [1,5,13,13,13]) {
    if (!remaining) break;
    const w=Math.min(v,remaining);
    weights.push(w);
    remaining-=w;
  }
  check(!remaining && weights.length<=5 && Math.max(...weights)*2<=27,'weights');
  let reachable=new Set([0]);
  for(const b of weights) {
    const next=new Set();
    for(const y of reachable) for(let d=-2;d<=2;++d) next.add(y+b*d);
    reachable=next;
  }
  for(let z=-M;z<=M;++z) {
    check(reachable.has(z),'coverage, M='+M);
    cases++;
  }
  const U=2*Math.ceil(M/2);
  const h=Math.floor((454*U-1)/(10*M));
  const used=weights.length+2*Math.ceil(h/27);
  maxUsed=Math.max(maxUsed,used);
  check(used<=9,'positions, M='+M);
}
const C=(3*60480/18)**4.5/256**8;
console.log({C,maxM:510*Math.sqrt(10)*C,baseCorrection:255*Math.sqrt(10)*C,cases,maxUsed});

'use strict';
// Fixed K=10 test. No floating-point comparison decides the entropy gap.
const check = (ok, s) => { if (!ok) throw new Error(s); };
const head = [1, 2, 4, 6];
const alternatives = ['AABB', 'CBAB', 'ACAB', 'CCBA', 'ABCA', 'CACA'];
for (let m=0; m<6; ++m) {
  const w = ch => head.reduce((s,x,i)=>s+(alternatives[m][i]===ch ? x : 0),0);
  check(w('A')===m+3 && w('B')===10-2*m && w('C')===m, 'midpoint');
}
check(6*55 - 15**2 === 35*3, 'Var(m)=35/12');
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
check(A<B, 'affine rank <= 9');
check(256n**4n < 6062n*12n*59049n, 'variance');
check(256**2<12*5462,'dither');
const V=6062*ss+5462+(35*510**2)/12;
check(V===12578925,'smoothed variance');
const n = BigInt(N);
// Entropy inequality using pi < 22/7 and e < 68/25.
// exp2(n * lower) = 6^n * n^(10n) / prod^10.
// exp2(n * upper) = (2*(22/7)*(68/25)*V)^(5n) / 2^(64n).
const left = 6n**n * n**(10n*n) * 2n**(64n*n) * (7n*25n)**(5n*n);
const right = prod**10n * (2n*22n*68n*BigInt(V))**(5n*n);
check(left>right,'strict entropy gap');
const H=Math.log2(N)-cnt.reduce((s,c)=>s+c*Math.log2(c),0)/N;
console.log({head,tail,sum,ss,hist,V,rank9Upper:String(A),answers:String(B),
  tritEntropy:H,lower:Math.log2(6)+10*H,upper:5*Math.log2(2*22*68*V/(7*25))-64,
  minIntegerRatio:String(left/right)});

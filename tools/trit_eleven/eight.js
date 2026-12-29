// Direct exact checks for the analytic eight-coordinate lemma.
// No interval mesh or numerical tolerance is used.
"use strict";
const check = (ok, why) => { if (!ok) throw Error(why); };
const v = 256n ** 8n, all = 256n ** 2n, used = 3n ** 10n;
const T = 60480n, L = T / 5n;
check(128n**2n * (3n*all**2n - 3n*used*all + used**2n)
      < 3n * 6056n * all**2n, "one-coordinate variance");
// Sum of the largest 59049 squared planar radii, scaled by 4 (trit_pair_mass.py).
check(2836477722n + 8n*6056n*4n*used < 4n*used*T, "combined variance");
check(5n*L === T && 3n*(T-L) === 16n*9072n && 9n*L === 2n*54432n, "peak scale");
const peak = 54432n * 9072n**4n; // A(T/5) = peak / v
check(6n**2n < 40n, "other constants below sqrt(40)");
check(40n * (1000n*peak)**2n < (126409n*v)**2n, "sqrt(40) A(T/5) < 126.409");
check(6n * 8n**4n < 80n * 7n**3n, "(t-1)(t+1)^4/t^3 at t=7");
check(3163n**2n > 10n*1000n**2n && 3n*578n**2n > 1000n**2n, "square roots");
check(3163n + 7n*578n < 7n*1040n, "tail norm below 1.04");
check(3n*T === 16n*11340n, "C(0) factor");
const c0 = 11340n**4n;
check(c0 * (255n**2n * 10n) < 587n*v, "tail prefactor");
check(587n * 8n * 104n < 100n * 7n**2n * 100n, "tail below 100");
const R = 45n*T + 255n**2n*10n;
check(1000000n*c0 < 902n*v, "eight top rows");
check((3n*T)**7n * 10000000n**2n < 14n**7n * (135n*v)**2n, "seven top rows");
check(R < 1840n**2n && 2n*1000n**2n < 1415n**2n, "rank-nine square roots");
// 256 sqrt(2) [ C(0) sqrt(R) + C7 R/2 ], over denominator 1000 * 20000000.
const area = 256n * 1415n * (20n*902n*1840n + 135n*R);
check(area < 8855n * 1000n * 20000000n, "rank-nine area below 8855");
check(4n*9000n**2n < 3n*102n**4n, "short vector below 102");
for (const [r,limit] of [[8n,60n],[9n,15n]]) {
  check((3n*T)**r < (2n*r)**r * (limit * 256n**(r-2n))**2n, "constant unit edges");
}
console.log("eight-coordinate bounds verified: rank 10 < 126.409, rank 9 area < 8855");

// Independent one-row enumeration for the full-rank affine case.
// With g = gcd(m,n,256), each integer value has at most 256g inputs.
// Every coefficient is a multiple of g. Unchosen coordinates may be zero.
function affineRows(g) {
  const hist = Array.from({length:11}, () => new Int32Array(255));
  hist[0][127] = 1;
  let count=0;
  const row = [];
  function dfs(i, remaining, largest, squares) {
    if (i === 10) {
      check(g === 1 && row[0]>=81 && row[0]<=87 &&
            row[1]>=27 && row[1]<=29 && row[2]===9, "unexpected row");
      ++count;
      return;
    }
    const src=hist[i], dst=hist[i+1], radius=127-remaining;
    for (let u=0; u<=Math.min(largest,remaining); u+=g) {
      // All remaining absolute values are <=u, with sum <=remaining.
      // The variance lower bound follows by adding uniform noise of width g.
      if (8*256**2*(squares + u*remaining) < 59049**2-(256*g)**2) continue;
      dst.fill(0);
      let ok=true;
      for(let z=127-radius; z<=127+radius; z+=g) {
        const v=src[z];
        if (!v) continue;
        dst[z-u]+=v;
        dst[z]+=v;
        dst[z+u]+=v;
        if (dst[z-u]>256*g || dst[z]>256*g || dst[z+u]>256*g) {
          ok=false;
          break;
        }
      }
      if (ok) {
        row.push(u);
        dfs(i+1,remaining-u,u,squares+u*u);
        row.pop();
      }
    }
  }
  dfs(0,127,127,0);
  return count;
}
for(let g=1; g<=128; g*=2) check(affineRows(g)===(g===1?118:0), "count "+g);
// Congruences of two rows with shared maximum, or maximum vs second.
check(6+2*(127-81)<=127 && 2*29<81,"shared maximum");
for(let u=81;u<=87;u++) for(let v=27;v<=29;v++) {
  check(Math.abs(u-3*v)<=6 && Math.abs(256-3*u)<=13, "leading terms");
  check(6+13+46+3*(127-u-v)<=127 && 29+3*9<81 && 29+13<81, "second axis");
}
for(let k=1,r=1;k<=10;k++) {
  r=r*3%256;
  check(r!==1 && r!==255,"cycle "+k);
}
console.log("affine case verified: 118 scalar rows, no cycles through length 10");

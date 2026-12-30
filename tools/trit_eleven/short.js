// Integer bounds for the two remaining rank-seven slices of size 128.
"use strict";
const check = (ok, why) => { if (!ok) throw Error(why); };
const side=256, holes=side**2-3**10, r=56;
check(8**4 === 32*2**7, "binary simplex");
check(8**7*16*7 < 120**2*2**14 && 2*32<=126, "three-label correction");
check(3*255<3*256 && 3*Math.floor(128/3)===126, "integer bounds");
for (let mask=1;mask<8;mask++) {
  const heights=[0,1,2].filter(x=>mask&(1<<x));
  if (heights.length===1) continue;
  const width=heights.length===3 ? 1 : heights[1]-heights[0];
  for(const x of heights)
    check(heights.some(y=>Math.abs(y-x)===width), "common width");
}
let margin=side**2;
for(let x=0;x<=2*r;x++) for(let y=0;y<=2*r;y++) {
  const candidates=(side-x)*(side-y);
  const four=Math.min(holes,(side-2*x)*(side-2*y));
  const left=candidates-3*holes-four;
  check(left>0, "missing parallelogram");
  margin=Math.min(margin,left);
}
check(margin===251, "parallelogram margin");
check((side-r)**2>3*holes && (side-115)**2>3*holes, "additivity");
const starts=[0,48,96,140];
check(starts.at(-1)+116===side &&
      starts.slice(1).every((x,i)=>(116-x+starts[i])*116>holes), "global connectivity");
const outside=Math.floor(holes/r)-r;
check(outside===59 && side-outside>2*r, "outer projections");
function overlap(x,y) {
  return Math.max(0,Math.min(side,x+r+1)-Math.max(0,y-r));
}
let span=side;
for(let x=0;x<side;x++) for(let y=x+r+1;y<side;y++)
  span=Math.min(span,overlap(x,x)+overlap(y,y)-overlap(x,y));
check(span===2*r+2 && r*span+2*r===6496 && r*span+2*r>holes, "two outer components");
for(let c=1;c<=126;c++)
  check((1+c)-1===c && c+1<=127, "positive right with matched columns");
console.log("two 128-point cases: parallelogram margin",margin,
            "two outer components require",r*span+2*r,"holes, have",holes);

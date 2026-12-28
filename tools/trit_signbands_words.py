"""Allow only the two address calculations and the exact stride replacements."""
from hashlib import sha256
from pathlib import Path
from struct import pack

from four512_words import assemble,linked_words
from trit_signs import SOURCE, check, require


def verify(before,after):
    require(len(before)==len(after)==1307,"A32 reader size")
    require(sha256(pack("<1307I",*before)).hexdigest()==
            "afeb07f15fd427481a1b2b70ef5f1073bbab9e2544d9745359c06a7b40ded436",
            "base reader changed")
    changed={i:(x,y) for i,(x,y) in enumerate(zip(before,after)) if x!=y}
    require(changed=={
        688:(0xe0811003,0xe021139e),1209:(0xe0811003,0xe021139e), # ADD -> MLA
        697:(0xe4913014,0xe4913004),717:(0xe4913014,0xe4913008),
        753:(0xe4913014,0xe4913004),1219:(0xe0d131b4,0xe0d130b2),
        1233:(0xe0d131b4,0xe0d130b2),1254:(0xe4913014,0xe4913004),
        1281:(0xe4913014,0xe4913004)},"unexpected plane offsets")
    check(before)
    print("verified 2 base addresses and 7 stride changes")


if __name__=="__main__":
    import sys
    if sys.argv[1:]:
        for name in sys.argv[1:]:
            verify(linked_words(Path(name),"tritSignsARM")[1],
                   linked_words(Path(name),"tritPlanesARM")[1])
    else:
        verify(assemble(SOURCE),assemble(SOURCE.with_name("trit_signs_planes_arm.s")))

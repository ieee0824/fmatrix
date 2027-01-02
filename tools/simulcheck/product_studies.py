"""Matched product studies with three independent inputs per depth."""
from dataclasses import dataclass


@dataclass(frozen=True)
class ProductStudy:
    name: str
    series: int
    side: int
    depths: tuple
    controls: tuple
    candidates: tuple
    extra: tuple = ()
    height: int = 0

    def jobs(self):
        return [(f"{self.name}-{k}{tag}", str(self.side))
                for tag in ("", "-a", "-b") for k in self.depths]

    def comparisons(self):
        out = {}
        for method in self.candidates:
            for control in ("dense", *self.controls):
                out[f"{method}_{control}"] = ({method}, {control})
            if method != self.name:
                out[f"{self.name}_{method}"] = ({self.name}, {method})
        for method in self.controls:
            out[f"{method}_dense"] = ({method}, {"dense"})
        for left, right in self.extra:
            out[f"{left}_{right}"] = ({left}, {right})
        return out


STUDIES = (
    ProductStudy("prefix", 605, 640, (4096, 8192, 16384, 32768),
                 ("pair", "screen", "norms", "each"),
                 ("prefix", "fixed", "mix", "shortcut", "stack"),
                 (("mix", "shortcut"), ("norms", "each"))),
    ProductStudy("sidon", 606, 2112, (768, 896, 1024, 1088),
                 ("two", "cols", "scaled", "adjacent"),
                 ("sidon", "cubic", "eleven", "whole", "rebound", "fresh", "scalein", "elevenin"),
                 (("fresh", "scalein"), ("fresh", "elevenin"), ("elevenin", "scalein"), ("eleven", "elevenin"), ("scaled", "scalein"), ("eleven", "cubic"))),
    ProductStudy("sixsum", 607, 2112, (896, 1024, 1088, 1152),
                 ("cols", "scaled", "cubic", "sidon"),
                 ("sixsum", "maxsix", "base408", "fixed460", "eachsix", "binary"),
                 (("maxsix", "base408"), ("base408", "eachsix"), ("fixed460", "maxsix"))),
    ProductStudy("recenter", 608, 1440, (4096, 8192, 16384, 32768),
                 ("plain5", "pair5", "reset", "resetout"),
                 ("recenter", "support", "mixed", "outside", "tight"),
                 (("pair5", "plain5"), ("pair5", "resetout"), ("reset", "resetout"), ("resetout", "plain5"))),
    ProductStudy("weave", 609, 1920, (800, 896, 1024, 1152),
                 ("plain5", "cols5", "pair5", "waves", "planes"),
                 ("weave", "padded", "flat", "flat8", "checked", "single5", "blind", "scaled"),
                 (("padded", "flat"), ("padded", "flat8"), ("flat", "flat8"), ("checked", "blind"), ("cols5", "pair5"), ("waves", "pair5"), ("checked", "scaled"), ("single5", "scaled"))),
    ProductStudy("tall", 610, 160, (1024, 1536, 2048, 3072),
                 ("plain5", "cols5", "pair5", "waves", "resident"),
                 ("tall", "first", "more", "roots", "grid16", "grid32", "grid64", "retain"),
                 (("more", "first"), ("roots", "more"), ("grid16", "grid32"), ("grid32", "grid64"), ("retain", "more"), ("waves", "resident"), ("waves", "pair5"), ("resident", "pair5")), height=8192),
)
NAMES = tuple(item.name for item in STUDIES)


def register(group):
    for item in STUDIES:
        group.add_argument("--" + item.name, action="store_const", dest="product", const=item)

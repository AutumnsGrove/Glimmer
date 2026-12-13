"""Cut a public-domain chapter into paragraphs and quoted spans. Stdlib only.

A span is one run of text between a pair of curly double quotes. A quotation that continues across
paragraphs (opened with no closing mark at the end of the paragraph) is treated as one span per paragraph,
which is how Gutenberg prints it.
"""
import re, sys, urllib.request, pathlib

SOURCES = {
    "alice": ("https://www.gutenberg.org/cache/epub/11/pg11.txt", "CHAPTER VII.", "CHAPTER VIII."),
    "pp": ("https://www.gutenberg.org/cache/epub/1342/pg1342.txt", "It is a truth universally acknowledged", "CHAPTER II."),
}

def fetch(name, cache):
    url, start, end = SOURCES[name]
    p = pathlib.Path(cache) / f"{name}.txt"
    if not p.exists():
        p.write_bytes(urllib.request.urlopen(url, timeout=60).read())
    t = p.read_text(encoding="utf-8").replace("\r", "")
    # the last occurrence of the start marker that is followed by prose, not the contents list
    starts = [m.start() for m in re.finditer(re.escape(start), t)]
    i = starts[-1] if name == "alice" else starts[0]
    j = t.index(end, i + 10)
    return t[i:j]

def paragraphs(chapter):
    out = []
    for block in re.split(r"\n\s*\n", chapter):
        s = " ".join(line.strip() for line in block.splitlines()).strip()
        if s:
            out.append(s)
    return out

def spans(paras):
    """[(para_index, start, end, text)] for every quoted run, offsets into that paragraph."""
    out = []
    for pi, p in enumerate(paras):
        pos = 0
        while True:
            a = p.find("“", pos)
            if a < 0:
                break
            b = p.find("”", a + 1)
            end = b + 1 if b >= 0 else len(p)
            out.append((pi, a, end, p[a:end]))
            pos = end
    return out

if __name__ == "__main__":
    name, cache = sys.argv[1], sys.argv[2]
    ch = fetch(name, cache)
    ps = paragraphs(ch)
    sp = spans(ps)
    print(f"{len(ps)} paragraphs, {len(sp)} quoted spans, {len(ch.split())} words", file=sys.stderr)
    for k, (pi, a, b, t) in enumerate(sp):
        print(f"[{k}] p{pi}: {t[:150]}")

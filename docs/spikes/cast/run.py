"""Spike S9: who says this quoted span? A free rule baseline against Jev (typesafe/jev-1.14).

    python3 run.py CACHE_DIR [baseline|window|chapter] [alice|pp]

The call goes to OpenRouter's Decisions API. No key is read here: in the session this was run from, the
host's proxy supplies it, and this file never sees or stores one. It prints a table and writes nothing.
"""
import json, re, sys, time, urllib.request, pathlib
import spans as S

URL = "https://openrouter.ai/api/alpha/decisions"
MODEL = "typesafe/jev-1.14"
HERE = pathlib.Path(__file__).parent

ALIASES = {
    "Alice": ["Alice"], "March Hare": ["March Hare", "Hare"], "Hatter": ["Hatter"], "Dormouse": ["Dormouse"],
    "Mrs. Bennet": ["his lady", "his wife", "Mrs. Bennet"], "Mr. Bennet": ["Mr. Bennet"],
}
VERBS = r"(?:said|replied|cried|asked|added|remarked|returned|continued|exclaimed|muttered|grumbled|sighed|thought|went on)"

def load(name):
    g = json.load(open(HERE / "gold.json"))[name]
    ps = S.paragraphs(S.fetch(name, CACHE))
    sp = S.spans(ps)[: len(g["spans"])]
    return g, ps, sp

def outside(p, sp_in_p):
    """The paragraph with its quoted spans cut out: what the narration says around them."""
    out, pos = [], 0
    for a, b in sp_in_p:
        out.append(p[pos:a]); pos = b
    out.append(p[pos:])
    return " ".join(out)

def baseline(g, ps, sp):
    """Tags and alternation only: no model, no cost."""
    cast = list(g["cast"])
    got = []
    by_par = {}
    for k, (pi, a, b, t) in enumerate(sp):
        by_par.setdefault(pi, []).append((a, b))
    seen_in_par = {}
    for k, (pi, a, b, t) in enumerate(sp):
        n = seen_in_par.get(pi, 0); seen_in_par[pi] = n + 1
        narr = outside(ps[pi], by_par[pi])
        found = []
        for who in cast:
            for al in ALIASES[who]:
                m = re.search(rf"(?:{VERBS}\s+(?:the\s+)?{re.escape(al)}\b)|(?:\b{re.escape(al)}\s+(?:\w+\s+){{0,2}}{VERBS})", narr)
                if m: found.append((m.start(), who))
        if found:
            who = min(found)[1]
        elif n > 0 and got:
            who = got[-1]
        else:
            # an untagged paragraph: the most recent speaker who was not the last one
            last = got[-1] if got else None
            prior = [c for c in reversed(got) if c != last]
            who = prior[0] if prior else next((c for c in cast if c != last), cast[0])
        got.append(who)
    return [(w, 1.0) for w in got]

def mark(p, a, b, tag):
    return p[:a] + f"⟦{tag}: " + p[a:b] + " ⟧" + p[b:]

def post(body):
    req = urllib.request.Request(URL, json.dumps(body).encode(), {"Content-Type": "application/json"})
    t0 = time.time()
    with urllib.request.urlopen(req, timeout=120) as r:
        d = json.load(r)
    return d, time.time() - t0

def question(who_list, g, k=None):
    crit = dict(g["cast"]); crit["Narrator"] = "the story's narrator, not a character; use only if no character speaks the marked words"
    where = "the words marked ⟦ ⟧" if k is None else f"the words marked ⟦{k}: ⟧"
    return {"type": "choice", "instructions": f"Which character speaks {where}? Answer with the one who says them aloud or thinks them, not the one they are spoken to.", "criteria": crit}

def window(g, ps, sp):
    got, cost, secs = [], 0.0, 0.0
    for k, (pi, a, b, t) in enumerate(sp):
        lo = max(0, pi - 2)
        state = "\n\n".join(ps[lo:pi] + [mark(ps[pi], a, b, "x")] + ps[pi + 1: pi + 2])
        d, dt = post({"model": MODEL, "state": state, "questions": {"who": question(None, g)}})
        ans = d["answers"]["who"]
        got.append((ans["choice"], ans["confidence"])); cost += d["usage"]["cost"]; secs += dt
    return got, cost, secs

def chapter(g, ps, sp):
    marks = {}
    for k, (pi, a, b, t) in enumerate(sp):
        marks.setdefault(pi, []).append((a, b, k))
    paras = []
    for pi, p in enumerate(ps):
        for a, b, k in sorted(marks.get(pi, []), reverse=True):
            p = mark(p, a, b, str(k))
        paras.append(p)
    state = "\n\n".join(paras)
    qs = {f"s{k}": question(None, g, k) for k in range(len(sp))}
    d, dt = post({"model": MODEL, "state": state, "questions": qs})
    got = [(d["answers"][f"s{k}"]["choice"], d["answers"][f"s{k}"]["confidence"]) for k in range(len(sp))]
    return got, d["usage"]["cost"], dt, d["usage"]["input_tokens"]

def score(name, method, got, g, extra=""):
    gold = g["spans"]
    rows = [(i, gold[i], w, c) for i, (w, c) in enumerate(got) if gold[i] is not None]
    ok = sum(1 for _, gw, w, _ in rows if gw == w)
    print(f"\n{name} / {method}: {ok}/{len(rows)} right ({100*ok/len(rows):.0f}%) {extra}")
    for lo, hi in [(0.95, 1.01), (0.8, 0.95), (0.0, 0.8)]:
        b = [r for r in rows if lo <= r[3] < hi]
        if b and method != "baseline":
            print(f"  confidence {lo:.2f}-{min(hi,1):.2f}: {sum(1 for r in b if r[1]==r[2])}/{len(b)} right")
    for i, gw, w, c in rows:
        if gw != w:
            print(f"  wrong [{i}] gold={gw} got={w} conf={c:.2f}")

if __name__ == "__main__":
    CACHE = sys.argv[1]
    method = sys.argv[2] if len(sys.argv) > 2 else "baseline"
    for name in (sys.argv[3:] or ["alice", "pp"]):
        g, ps, sp = load(name)
        if method == "baseline":
            score(name, method, baseline(g, ps, sp), g)
        elif method == "window":
            got, cost, secs = window(g, ps, sp)
            score(name, method, got, g, f"cost ${cost:.5f}, {secs:.1f}s over {len(sp)} requests")
        else:
            got, cost, secs, tok = chapter(g, ps, sp)
            score(name, method, got, g, f"cost ${cost:.5f}, {secs:.1f}s, 1 request, {tok} input tokens")

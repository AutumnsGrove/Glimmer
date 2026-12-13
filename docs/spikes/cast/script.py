"""Spike S9, tier 1: a script with labelled lines is parsed with no model.

    python3 script.py CACHE_DIR

Berkeley's Three Dialogues (Gutenberg 4724) labels each turn "PHILONOUS." at the start of a paragraph, then
abbreviated to "PHIL." and "HYL." for the rest of the book, so a parser has to learn the short forms. That is the same shape as The Courage to Be Disliked's "Philosopher:" and "Youth:".
"""
import re, sys, urllib.request, pathlib, collections

cache = pathlib.Path(sys.argv[1]); cache.mkdir(parents=True, exist_ok=True)
p = cache / "berkeley.txt"
if not p.exists():
    p.write_bytes(urllib.request.urlopen("https://www.gutenberg.org/cache/epub/4724/pg4724.txt", timeout=60).read())
t = p.read_text(encoding="utf-8").replace("\r", "")
paras = [" ".join(b.split()) for b in re.split(r"\n\s*\n", t) if b.strip()]
label = re.compile(r"^(HYLAS|HYL|PHILONOUS|PHIL)\.\s+(.*)$")
full = {"HYL": "HYLAS", "PHIL": "PHILONOUS"}
turns = [(full.get(m.group(1), m.group(1)), m.group(2)) for q in paras if (m := label.match(q))]
words = collections.Counter()
for who, text in turns:
    words[who] += len(text.split())
print(f"{len(paras)} paragraphs, {len(turns)} labelled turns")
for who, n in words.items():
    print(f"  {who}: {n} words")
unlabelled = [q for q in paras if not label.match(q) and q.isupper() is False]
print(f"  {len(unlabelled)} paragraphs with no label (headings, licence, front matter)")

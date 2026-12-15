// How the voice picker words things. The catalogue gives ids and breaker states; people get names and
// plain sentences. The UI never names a machine (AGENTS.md), so a chain entry is only ever "the second one".

import type { Catalogue } from './api.ts';

// Kokoro's id convention: a language letter, a gender letter, an underscore, then the name (af_heart).
const LANGUAGES: Record<string, string> = {
  a: 'American',
  b: 'British',
  e: 'Spanish',
  f: 'French',
  h: 'Hindi',
  i: 'Italian',
  j: 'Japanese',
  p: 'Portuguese',
  z: 'Mandarin',
};

export interface VoiceInfo {
  id: string;
  name: string;
  /** "American, female", or empty for an id that does not follow the convention. */
  detail: string;
}

export function voiceInfo(id: string): VoiceInfo {
  const m = /^([a-z])([fm])_(.+)$/.exec(id);
  const language = m ? LANGUAGES[m[1]!] : undefined;
  if (!m || !language) return { id, name: titleCase(id), detail: '' };
  return { id, name: titleCase(m[3]!), detail: `${language}, ${m[2] === 'f' ? 'female' : 'male'}` };
}

function titleCase(s: string): string {
  return s
    .split(/[_\s]+/)
    .filter(Boolean)
    .map((w) => w[0]!.toUpperCase() + w.slice(1))
    .join(' ');
}

/** The voices to offer: the catalogue's, with the document's own and the default always present, so a box
 *  that is asleep still lets her keep what she has. The current voice comes first, then the default. */
export function offered(cat: Catalogue | undefined, current: string): VoiceInfo[] {
  const ids = [current, cat?.default_voice, ...(cat?.voices ?? [])];
  const seen = new Set<string>();
  const out: VoiceInfo[] = [];
  for (const id of ids) {
    if (!id || seen.has(id)) continue;
    seen.add(id);
    out.push(voiceInfo(id));
  }
  return out;
}

export function entryLabel(index: number, e?: Catalogue['entries'][number]): string {
  // The unit comes first: a chain that is only a paid key still has a fallback, and calling it "Voice box"
  // would be the one place the UI named a machine's role wrongly.
  if (e?.granularity === 'chapter') return 'Fallback';
  if (index === 0) return 'Voice box';
  if (index === 1) return 'Second voice box';
  return `Voice box ${index + 1}`;
}

/** What an entry costs and when it is used, in plain words. The first entry carries the model's note; a
 *  fallback says so and says its price, because that is the one that spends money. */
export function entryNote(cat: Catalogue, e: Catalogue['entries'][number], index: number): string {
  if (e.granularity === 'chapter') {
    const cost = e.cost_per_audio_hour_usd ?? 0;
    return cost === 0
      ? 'Used when the voice boxes are asleep'
      : `Used when the voice boxes are asleep · about $${cost.toFixed(2)} per audio hour`;
  }
  return index === 0 ? modelNote(cat) : 'Same voices · tried next';
}

export type EntryState = 'Online' | 'Asleep' | 'Recovering';

/** Asleep is a failed live probe. A box that answered while its breaker is still open, or is on probation
 *  from earlier failures, is Recovering; only a clean answer with no failures is Online. */
export function entryState(e: Catalogue['entries'][number]): EntryState {
  if (!e.online) return 'Asleep';
  if (e.open_until || e.failures > 0) return 'Recovering';
  return 'Online';
}

export function modelNote(cat: Catalogue): string {
  const price =
    cat.cost_per_audio_hour_usd === 0
      ? 'Free'
      : `About $${cat.cost_per_audio_hour_usd.toFixed(2)} per audio hour`;
  const timings = { word: 'word timings', char: 'approximate timings', none: 'no highlight' }[
    cat.timings
  ];
  return `${price} · ${timings}`;
}

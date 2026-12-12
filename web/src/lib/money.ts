// What the paid fallback cost, said in words. Pure, so the rounding is tested rather than eyeballed in a
// component.
//
// The service speaks in millionths of a dollar (docs/API.md), because money that is summed should not drift.
// The shelf speaks in cents at most, because a chapter is about eight of them and a book is about a dollar.

/** "$0.08", "<$0.01", or '' for nothing spent. Callers add the words around it. */
export function formatMoney(micros: number): string {
  if (!Number.isFinite(micros) || micros <= 0) return '';
  // Anything over zero costs something, so the shelf never says "$0.00" and never hides a charge it did make.
  if (micros < 10_000) return '<$0.01';
  return `$${(micros / 1_000_000).toFixed(2)}`;
}

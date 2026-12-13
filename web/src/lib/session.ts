// What a route adopting the player does. A player is one per tab and outlives the reading route, so returning
// to the same document adopts it as it is; a different document replaces it (D41). Pure, so the rule is tested
// away from the Audio element.

export type Adoption = 'keep' | 'replace';

export function adoptionFor(open: string | null, next: string): Adoption {
  return open === next ? 'keep' : 'replace';
}

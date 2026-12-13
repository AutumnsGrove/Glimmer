<script lang="ts">
  import { coverHue, coverLetter } from './library.ts';

  // The cover is a letter on a tint of the document's own hue: no art to fetch, and always the same color on
  // every device (mockups/Library.dc.html).
  let {
    id,
    title,
    small = false,
    fill = false,
  }: { id: string; title: string; small?: boolean; fill?: boolean } = $props();
</script>

<span class="cover" class:small class:fill style="--hue: {coverHue(id)}" aria-hidden="true">
  {coverLetter(title)}
</span>

<style>
  .cover {
    display: grid;
    place-items: center;
    flex: none;
    width: 6.5rem;
    height: 8.75rem;
    border-radius: 0.75rem;
    background: oklch(0.52 0.1 var(--hue));
    color: oklch(0.96 0.02 var(--hue));
    font-family: var(--reading);
    font-weight: 700;
    font-size: 2.5rem;
  }

  .small {
    width: 3.25rem;
    height: 4.5rem;
    border-radius: 0.5rem;
    font-size: 1.5rem;
  }

  /* Fills its container, for the laptop's shelf grid (mockups/LibraryLaptop.dc.html). */
  .fill {
    width: 100%;
    height: auto;
    aspect-ratio: 3 / 4;
    font-size: clamp(2rem, 6vw, 3.25rem);
  }
</style>

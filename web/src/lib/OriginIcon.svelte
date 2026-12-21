<script lang="ts">
  import BookOpenText from '@lucide/svelte/icons/book-open-text';
  import Feather from '@lucide/svelte/icons/feather';
  import Globe from '@lucide/svelte/icons/globe';
  import Ship from '@lucide/svelte/icons/ship';
  import Sparkles from '@lucide/svelte/icons/sparkles';

  // One glyph per origin (D62): the known apps have their own, and any other origin gets a neutral globe.
  // A Map, not a plain object, so an origin named like an Object.prototype key can never be misread as known.
  const ICONS = new Map<string, typeof Globe>([
    ['harbor', Ship],
    ['ink', Feather],
    ['polaris', Sparkles],
  ]);

  let { origin = '', mine = false }: { origin?: string; mine?: boolean } = $props();

  const Icon = $derived(mine ? BookOpenText : (ICONS.get(origin.trim().toLowerCase()) ?? Globe));
</script>

<Icon />

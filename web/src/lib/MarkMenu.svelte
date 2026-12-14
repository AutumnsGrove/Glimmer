<script lang="ts">
  import Check from '@lucide/svelte/icons/check';
  import Copy from '@lucide/svelte/icons/copy';
  import Highlighter from '@lucide/svelte/icons/highlighter';
  import MessageSquare from '@lucide/svelte/icons/message-square';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import type { MarkColor } from '#lib/api.ts';
  import { MARK_COLORS, MARK_HEX, MARK_NAME } from '#lib/markstyle.ts';

  // The floating menu a selection opens (mockups/Annotate.dc.html). Editing an existing highlight opens the
  // same shape with the four colors and Remove (AnnotateLaptop.dc.html). Every control is at least 44 px.
  let {
    mode,
    x,
    y,
    below,
    color,
    onhighlight,
    onnote,
    oncopy,
    oncolor,
    onremove,
  }: {
    mode: 'new' | 'edit';
    x: number;
    y: number;
    below: boolean;
    color: MarkColor;
    onhighlight?: () => void;
    onnote: () => void;
    oncopy: () => void;
    oncolor?: (c: MarkColor) => void;
    onremove?: () => void;
  } = $props();
</script>

<div
  class="menu"
  class:below
  role="toolbar"
  aria-label={mode === 'new' ? 'Selection' : 'Highlight'}
  style="left: {x}px; top: {y}px"
>
  {#if mode === 'new'}
    <button onclick={onhighlight} aria-label="Highlight">
      <Highlighter />
      <span class="dot" style="--dot: {MARK_HEX[color]}"></span>
      Highlight
    </button>
  {/if}

  <button onclick={onnote} aria-label="Note">
    <MessageSquare />
    Note
  </button>

  {#if mode === 'edit'}
    {#each MARK_COLORS as c (c)}
      <button
        class="color"
        aria-pressed={c === color}
        aria-label={c === color ? `${MARK_NAME[c]}, selected` : MARK_NAME[c]}
        onclick={() => oncolor?.(c)}
      >
        <span class="dot" style="--dot: {MARK_HEX[c]}"></span>
        {#if c === color}
          <Check class="check" />
        {/if}
      </button>
    {/each}
  {/if}

  <button onclick={oncopy} aria-label="Copy">
    <Copy />
    Copy
  </button>

  {#if mode === 'edit'}
    <button class="remove" onclick={onremove} aria-label="Remove">
      <Trash2 />
      Remove
    </button>
  {/if}
</div>

<style>
  .menu {
    position: fixed;
    z-index: 30;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0.125rem;
    max-width: calc(100vw - 1rem);
    padding: 0.25rem;
    border: 1px solid var(--line);
    border-radius: 1.75rem;
    background: var(--raised);
    box-shadow: 0 10px 28px oklch(0.1 0.03 295 / 0.5);
    transform: translate(-50%, calc(-100% - 0.5rem));
    white-space: nowrap;
  }

  .menu.below {
    transform: translate(-50%, 0.5rem);
  }

  button {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: var(--target);
    min-height: var(--target);
    padding: 0 0.875rem;
    border: 0;
    border-radius: 1.375rem;
    background: none;
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 600;
  }

  .color {
    padding: 0;
    justify-content: center;
  }

  .remove {
    color: var(--danger);
  }

  .menu :global(svg) {
    width: 1.25rem;
    height: 1.25rem;
    flex: none;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .color :global(.check) {
    position: absolute;
    width: 0.875rem;
    height: 0.875rem;
    stroke-width: 3;
    color: var(--text);
  }

  .color {
    position: relative;
  }

  .dot {
    width: 0.875rem;
    height: 0.875rem;
    flex: none;
    border-radius: 50%;
    background: var(--dot);
  }

  .color .dot {
    width: 1.125rem;
    height: 1.125rem;
  }
</style>

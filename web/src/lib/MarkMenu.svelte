<script lang="ts">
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
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M4 20h5" /><path d="M13.5 5.5l5 5-8 8H6v-4.5z" /><path d="M12 7l5 5" />
      </svg>
      <span class="dot" style="--dot: {MARK_HEX[color]}"></span>
      Highlight
    </button>
  {/if}

  <button onclick={onnote} aria-label="Note">
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 5h14v10H11l-4 4v-4H5z" /></svg>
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
          <svg class="check" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M5 12.5l4.5 4.5L19 7.5" />
          </svg>
        {/if}
      </button>
    {/each}
  {/if}

  <button onclick={oncopy} aria-label="Copy">
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <rect x="8" y="8" width="11" height="12" rx="2" /><path d="M5 15V6a2 2 0 0 1 2-2h8" />
    </svg>
    Copy
  </button>

  {#if mode === 'edit'}
    <button class="remove" onclick={onremove} aria-label="Remove">
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M5 7h14M9 7V4h6v3M7 7l1 13h8l1-13" />
      </svg>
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

  svg {
    width: 1.25rem;
    height: 1.25rem;
    flex: none;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .color .check {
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

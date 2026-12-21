<script lang="ts">
  import X from '@lucide/svelte/icons/x';
  import type { Snippet } from 'svelte';

  // One sheet anatomy for every sheet outside the reader (D62): a grabber, a title row with Close, a
  // scrolling body and a footer pinned to the thumb. A phone gets a bottom sheet; a wide screen a centred
  // 560 px dialog. A tinted sheet (a book's own) washes the whole surface in that book's hue.
  let {
    dialog = $bindable(),
    title,
    titleId = 'sheet-title',
    describedBy,
    hue = null,
    onclose,
    children,
    footer,
  }: {
    dialog?: HTMLDialogElement;
    title: string;
    titleId?: string;
    describedBy?: string;
    hue?: number | null;
    onclose?: () => void;
    children?: Snippet;
    footer?: Snippet;
  } = $props();

  export function showModal() {
    dialog?.showModal();
  }

  export function close() {
    dialog?.close();
  }
</script>

<dialog
  bind:this={dialog}
  aria-labelledby={titleId}
  aria-describedby={describedBy}
  class:tinted={hue !== null}
  style={hue !== null ? `--h: ${hue};` : undefined}
  {onclose}
>
  <div class="grip" aria-hidden="true"></div>
  <header class="sh2">
    <h2 id={titleId}>{title}</h2>
    <button class="close" aria-label="Close" onclick={() => dialog?.close()}>
      <X />
    </button>
  </header>
  <div class="body">
    {@render children?.()}
  </div>
  {#if footer}
    <footer class="sfoot">
      {@render footer()}
    </footer>
  {/if}
</dialog>

<style>
  dialog {
    width: 100%;
    max-width: none;
    max-height: calc(100dvh - 4.5rem);
    margin: auto auto 0;
    padding: 0;
    border: 0;
    border-radius: 2rem 2rem 0 0;
    background: var(--raised);
    color: var(--text);
    box-shadow:
      inset 0 1px 0 var(--edge),
      0 -30px 60px -20px oklch(0 0 0 / 0.7);
    overflow: hidden;
  }

  dialog.tinted {
    background: linear-gradient(
      180deg,
      oklch(0.4 0.1 var(--h)) 0,
      oklch(0.28 0.075 var(--h)) 260px,
      oklch(0.22 0.04 var(--h)) 100%
    );
    box-shadow:
      inset 0 1px 0 oklch(1 0 0 / 0.16),
      0 -30px 60px -20px oklch(0 0 0 / 0.7);
  }

  dialog[open] {
    display: flex;
    flex-direction: column;
  }

  dialog::backdrop {
    background: oklch(0 0 0 / 0.55);
  }

  .grip {
    flex: none;
    width: 2.5rem;
    height: 0.25rem;
    margin: 0.625rem auto 0.375rem;
    border-radius: 999px;
    background: var(--text-3);
    opacity: 0.5;
  }

  .sh2 {
    flex: none;
    height: 3.5rem;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 1.25rem;
  }

  h2 {
    flex: 1;
    min-width: 0;
    margin: 0;
    font-family: var(--reading);
    font-size: 1.5rem;
    font-weight: 700;
    line-height: 1.15;
    overflow-wrap: anywhere;
  }

  .close {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    flex: none;
    margin-right: -0.5rem;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: var(--text-2);
  }

  .close :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 0 1.25rem;
    overflow-y: auto;
  }

  .sfoot {
    flex: none;
    display: flex;
    gap: 0.625rem;
    padding: 0.75rem 1.25rem calc(1.25rem + env(safe-area-inset-bottom));
  }

  @media (min-width: 40rem) {
    dialog {
      width: min(35rem, calc(100% - 2rem));
      max-height: 92dvh;
      margin: auto;
      padding: 1.625rem 1.75rem 1.5rem;
      border-radius: 2rem;
      box-shadow:
        inset 0 1px 0 var(--edge),
        0 40px 80px -20px oklch(0 0 0 / 0.8);
    }

    .grip {
      display: none;
    }

    .sh2 {
      height: 3.25rem;
      padding: 0;
    }

    .close {
      margin-right: -0.75rem;
    }

    .body {
      padding: 0;
    }

    .sfoot {
      padding: 1.375rem 0 0;
    }
  }
</style>

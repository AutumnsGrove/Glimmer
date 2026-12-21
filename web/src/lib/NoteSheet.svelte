<script lang="ts">
  import Check from '@lucide/svelte/icons/check';
  import X from '@lucide/svelte/icons/x';
  import type { MarkColor } from '#lib/api.ts';
  import { MARK_COLORS, MARK_HEX, MARK_NAME } from '#lib/markstyle.ts';

  // The note sheet (mockups/Note.dc.html): the quote, the note, the four colors, Delete, Cancel and Save. A
  // note is a highlight with words, so its color is chosen here and nowhere else.
  let {
    dialog = $bindable(),
    onsave,
    ondelete,
  }: {
    dialog?: HTMLDialogElement;
    onsave: (note: string, color: MarkColor) => void;
    ondelete?: () => void;
  } = $props();

  let quote = $state('');
  let chosen = $state<MarkColor>('sky');
  let draft = $state('');
  let canDelete = $state(false);
  let area = $state<HTMLTextAreaElement>();

  export function open(q: string, color: MarkColor, note: string, deletable: boolean) {
    quote = q;
    chosen = color;
    draft = note;
    canDelete = deletable;
    dialog?.showModal();
    queueMicrotask(() => area?.focus());
  }

  export function close() {
    dialog?.close();
  }

  function save() {
    dialog?.close();
    onsave(draft.trim(), chosen);
  }
</script>

<dialog bind:this={dialog} aria-label="Note">
  <div class="grip" aria-hidden="true"></div>
  <header>
    <h2>Note</h2>
    <button class="close" aria-label="Close" onclick={() => dialog?.close()}>
      <X />
    </button>
  </header>

  <blockquote>{quote}</blockquote>

  <label>
    <span>Your note</span>
    <textarea bind:this={area} bind:value={draft} placeholder="Your note"></textarea>
  </label>

  <p class="label">Color</p>
  <div class="colors" role="group" aria-label="Color">
    {#each MARK_COLORS as c (c)}
      <button
        aria-pressed={c === chosen}
        aria-label={c === chosen ? `${MARK_NAME[c]}, selected` : MARK_NAME[c]}
        onclick={() => (chosen = c)}
      >
        <span class="dot" style="--dot: {MARK_HEX[c]}"></span>
        <span class="name">{MARK_NAME[c]}</span>
        {#if c === chosen}
          <Check class="check" />
        {/if}
      </button>
    {/each}
  </div>

  <footer>
    {#if canDelete}
      <button class="delete" onclick={() => ondelete?.()}>Delete</button>
    {/if}
    <button class="cancel" onclick={() => dialog?.close()}>Cancel</button>
    <button class="save" onclick={save}>Save</button>
  </footer>
</dialog>

<style>
  dialog {
    width: 100%;
    max-width: none;
    max-height: 92dvh;
    margin: auto auto 0;
    padding: 0 1.25rem calc(1.25rem + env(safe-area-inset-bottom));
    border: 0;
    border-radius: 2rem 2rem 0 0;
    background: var(--raised);
    color: var(--text);
    box-shadow:
      inset 0 1px 0 var(--edge),
      0 -30px 60px -20px oklch(0 0 0 / 0.7);
    overflow-y: auto;
  }

  dialog[open] {
    display: grid;
    gap: 0.75rem;
    align-content: start;
  }

  dialog::backdrop {
    background: oklch(0 0 0 / 0.55);
  }

  @media (min-width: 40rem) {
    dialog {
      width: min(35rem, calc(100% - 2rem));
      margin: auto;
      padding: 1.625rem 1.75rem 1.5rem;
      border-radius: 2rem;
    }
    .grip {
      display: none;
    }
  }

  .grip {
    width: 2.5rem;
    height: 0.25rem;
    margin: 0.625rem auto;
    border-radius: 999px;
    background: var(--text-3);
    opacity: 0.5;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  h2 {
    margin: 0;
    font-family: var(--reading);
    font-size: 1.5rem;
    font-weight: 700;
  }

  .close {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-right: -0.5rem;
    border: 0;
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
  }

  blockquote {
    margin: 0;
    padding: 0.5rem 0.75rem;
    border-left: 3px solid var(--line);
    color: var(--text-2);
    font-family: var(--reading);
    font-size: 1rem;
    line-height: 1.5;
  }

  label {
    display: grid;
    gap: 0.375rem;
    font-size: 0.8125rem;
    color: var(--text-2);
  }

  textarea {
    min-height: 8rem;
    padding: 0.75rem;
    border: 0;
    border-radius: 1.125rem;
    background: var(--panel);
    color: var(--text);
    font-family: var(--reading);
    font-size: 1rem;
    line-height: 1.5;
    resize: vertical;
  }

  .label {
    margin: 0;
    font-size: 0.8125rem;
    color: var(--text-2);
  }

  .colors {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 0.375rem;
  }

  .colors button {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--target);
    padding: 0 0.75rem;
    border: 0;
    border-radius: 999px;
    background: var(--panel);
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  .colors button[aria-pressed='true'] {
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .dot {
    width: 1rem;
    height: 1rem;
    flex: none;
    border-radius: 50%;
    background: var(--dot);
  }

  .colors :global(.check) {
    margin-left: auto;
    width: 1rem;
    height: 1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.6;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  footer {
    display: flex;
    gap: 0.5rem;
    margin-top: 0.25rem;
  }

  footer button {
    min-height: var(--target);
    padding: 0 1.25rem;
    border-radius: 999px;
    font-family: var(--ui);
    font-weight: 600;
  }

  .delete {
    margin-right: auto;
    border: 0;
    background: none;
    color: var(--danger);
  }

  .cancel {
    border: 1px solid var(--line);
    background: transparent;
    color: var(--text);
  }

  .save {
    border: 0;
    background: var(--chalk);
    color: var(--chalk-ink);
  }
</style>

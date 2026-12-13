<script lang="ts">
  // A small confirmation for one reversible thing. The bigger, measured confirmation (what a document would
  // remove) is its own dialog in the shelf. Cancel comes first in the DOM, so it is what a modal focuses, and
  // Escape closes the dialog without running the action.
  let {
    dialog = $bindable(),
    title,
    body,
    confirmLabel = 'Remove',
    onconfirm,
    onclose,
  }: {
    dialog?: HTMLDialogElement;
    title: string;
    body: string;
    confirmLabel?: string;
    onconfirm: () => void;
    onclose?: () => void;
  } = $props();

  function go() {
    dialog?.close();
    onconfirm();
  }

  export function showModal() {
    dialog?.showModal();
  }
</script>

<dialog
  bind:this={dialog}
  aria-labelledby="confirm-title"
  aria-describedby="confirm-body"
  {onclose}
>
  <h2 id="confirm-title">{title}</h2>
  <p id="confirm-body">{body}</p>
  <div class="acts">
    <button class="cancel" onclick={() => dialog?.close()}>Cancel</button>
    <button class="go" onclick={go}>{confirmLabel}</button>
  </div>
</dialog>

<style>
  dialog {
    width: min(100% - 2rem, 24rem);
    max-width: none;
    margin: auto;
    padding: 1.25rem;
    border: 1px solid var(--line);
    border-radius: 1.25rem;
    background: var(--panel);
    color: var(--text);
  }

  dialog[open] {
    display: grid;
    gap: 0.75rem;
  }

  dialog::backdrop {
    background: oklch(0.1 0.03 295 / 0.6);
  }

  h2 {
    margin: 0;
    font-family: var(--ui);
    font-size: 1.125rem;
    font-weight: 600;
  }

  p {
    margin: 0;
    color: var(--text-2);
    line-height: 1.5;
  }

  .acts {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
    margin-top: 0.25rem;
  }

  button {
    min-height: var(--target);
    padding: 0 1.25rem;
    border-radius: 999px;
    font-family: var(--ui);
    font-weight: 600;
  }

  .cancel {
    border: 1px solid var(--line);
    background: transparent;
    color: var(--text);
  }

  .go {
    border: 0;
    background: var(--danger);
    color: var(--pill-ink);
  }
</style>

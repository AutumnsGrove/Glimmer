<script lang="ts">
  import type { DocumentSummary } from '#lib/api.ts';
  import { isArticle, kindLabel, originHue, originLabel } from '#lib/library.ts';
  import Cover from './Cover.svelte';
  import OriginIcon from './OriginIcon.svelte';
  import Sheet from './Sheet.svelte';

  // One confirmation sheet for everything (D62, board C14): a confirmation that names the document first
  // says exactly what goes and what stays. Delete is the only red action in the chrome; every other
  // confirmation is chalk.
  let {
    dialog = $bindable(),
    title,
    body,
    confirmLabel = 'Remove',
    danger = false,
    doc = null,
    onconfirm,
    onclose,
  }: {
    dialog?: HTMLDialogElement;
    title: string;
    body: string;
    confirmLabel?: string;
    danger?: boolean;
    doc?: DocumentSummary | null;
    onconfirm: () => void;
    onclose?: () => void;
  } = $props();

  const uid = $props.id();
  const titleId = `confirm-title-${uid}`;
  const bodyId = `confirm-body-${uid}`;
  const article = $derived(doc ? isArticle(doc) : false);
  const by = $derived(
    doc ? doc.author.trim() || (article ? originLabel(doc.origin) : kindLabel(doc.source)) : '',
  );

  function go() {
    dialog?.close();
    onconfirm();
  }

  export function showModal() {
    dialog?.showModal();
  }
</script>

<Sheet bind:dialog {title} {titleId} describedBy={bodyId} {onclose}>
  {#snippet footer()}
    <button class="cancel" onclick={() => dialog?.close()}>Cancel</button>
    <button class="go" class:danger onclick={go}>{confirmLabel}</button>
  {/snippet}

  {#if doc}
    <div class="docline">
      {#if article}
        <span class="tile" style="--h: {originHue(doc.origin)}" aria-hidden="true">
          <OriginIcon origin={doc.origin} />
        </span>
      {:else}
        <Cover
          id={doc.id}
          title={doc.title}
          author={doc.author}
          origin={doc.origin}
          source={doc.source}
          size="line"
        />
      {/if}
      <div class="what">
        <b>{doc.title}</b>
        {#if by}<small>{by}</small>{/if}
      </div>
    </div>
  {/if}
  <p id={bodyId}>{body}</p>
</Sheet>

<style>
  .docline {
    display: flex;
    align-items: center;
    gap: 0.875rem;
    padding: 0.75rem;
    border-radius: 1.125rem;
    background: var(--panel);
  }

  .tile {
    flex: none;
    width: 2.5rem;
    height: 3.5rem;
    display: grid;
    place-items: center;
    border-radius: 0.4375rem;
    background: oklch(0.3 0.07 var(--h));
    color: oklch(0.86 0.08 var(--h));
    box-shadow: inset 0 1px 0 oklch(1 0 0 / 0.14);
  }

  .tile :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .what {
    min-width: 0;
  }

  .what b {
    display: block;
    font-family: var(--reading);
    font-size: 1.0625rem;
    font-weight: 700;
    line-height: 1.2;
    overflow-wrap: anywhere;
  }

  .what small {
    display: block;
    margin-top: 0.125rem;
    color: var(--text-3);
    font-family: var(--ui);
    font-size: 0.8125rem;
    line-height: 1.35;
  }

  p {
    margin: 0.25rem 0 0;
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.9375rem;
    line-height: 1.55;
  }

  .cancel,
  .go {
    min-height: 3rem;
    padding: 0 1.25rem;
    border: 0;
    border-radius: 999px;
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .cancel {
    flex: 1;
    background: transparent;
    color: var(--text);
    box-shadow: inset 0 0 0 1px var(--line);
  }

  .go {
    flex: 1.5;
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .go.danger {
    background: var(--danger-fill);
    color: var(--chalk-ink);
  }

  @media (min-width: 40rem) {
    .cancel,
    .go {
      flex: none;
      padding: 0 1.625rem;
    }
  }
</style>

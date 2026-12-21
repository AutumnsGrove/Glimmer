<script lang="ts">
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { api, messageOf } from '#lib/api.ts';
  import Sheet from './Sheet.svelte';

  type Tab = 'text' | 'link' | 'file';

  let { dialog = $bindable() }: { dialog?: HTMLDialogElement } = $props();

  let tab = $state<Tab>('text');
  let title = $state('');
  let text = $state('');
  let link = $state('');
  let file = $state<File | null>(null);
  let busy = $state(false);
  let error = $state('');

  const empty = $derived(tab === 'text' ? !text.trim() : tab === 'link' ? !link.trim() : !file);

  async function add(listen: boolean) {
    if (tab === 'text') await addText(listen);
    else if (tab === 'link') await addLink(listen);
    else await addFile(listen);
  }

  async function addText(listen: boolean) {
    if (!text.trim() || busy) return;
    busy = true;
    error = '';
    try {
      const doc = await api.addText(text, title.trim());
      await goto(resolve('/read/[id]', { id: doc.id }), { state: { listen } });
    } catch (e) {
      error = messageOf(e);
      busy = false;
    }
  }

  async function addLink(listen: boolean) {
    if (!link.trim() || busy) return;
    busy = true;
    error = '';
    try {
      const doc = await api.addLink(link.trim());
      await goto(resolve('/read/[id]', { id: doc.id }), { state: { listen } });
    } catch (e) {
      error = messageOf(e);
      busy = false;
    }
  }

  async function addFile(listen: boolean) {
    if (!file || busy) return;
    busy = true;
    error = '';
    try {
      const doc = await api.addFile(file);
      await goto(resolve('/read/[id]', { id: doc.id }), { state: { listen } });
    } catch (e) {
      error = messageOf(e);
      busy = false;
    }
  }
</script>

<Sheet bind:dialog title="Add something" titleId="add-title">
  {#snippet footer()}
    <button class="ghost" disabled={empty || busy} onclick={() => void add(false)}>Add only</button>
    <button class="chalk" disabled={empty || busy} onclick={() => void add(true)}>
      Add and listen
    </button>
  {/snippet}

  <div class="tabs" role="tablist" aria-label="What to add">
    {#each [['text', 'Text'], ['link', 'Link'], ['file', 'File']] as const as [id, label] (id)}
      <button
        role="tab"
        aria-selected={tab === id}
        class:on={tab === id}
        onclick={() => {
          tab = id;
          error = '';
        }}
      >
        {label}
      </button>
    {/each}
  </div>

  {#if tab === 'text'}
    <div class="field">
      <label for="title">Title</label>
      <input id="title" bind:value={title} placeholder="Optional" autocomplete="off" />
    </div>
    <div class="field">
      <label for="text">Text</label>
      <textarea id="text" bind:value={text} rows="7" placeholder="Paste what you want to hear."
      ></textarea>
    </div>
    <p class="hint">Up to 4 MiB of text. Pasting the same text twice adds it once.</p>
  {:else if tab === 'link'}
    <div class="field">
      <label for="link">Link</label>
      <input
        id="link"
        type="url"
        inputmode="url"
        bind:value={link}
        placeholder="https://example.com/an-article"
        autocomplete="off"
      />
    </div>
    <p class="hint">
      One page at a time. The box keeps the words and drops the menus, the cookie banners and the
      footers, and takes the title from the page itself. Up to 5 MiB.
    </p>
  {:else}
    <div class="field">
      <label for="file">File</label>
      <input
        id="file"
        class="file"
        type="file"
        accept=".epub,.md,.markdown,.txt,application/epub+zip,text/plain,text/markdown"
        onchange={(e) => (file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null)}
      />
    </div>
    <p class="hint">
      An epub arrives with its chapters, so the contents list is the book's own. A markdown file's
      headings become its chapters. Up to 25 MiB.
    </p>
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}
</Sheet>

<style>
  .tabs {
    display: flex;
    gap: 0.5rem;
  }

  .tabs button {
    flex: 1;
    height: var(--target);
    border: 0;
    border-radius: 999px;
    background: var(--panel);
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 500;
  }

  .tabs button.on {
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .field {
    display: grid;
    gap: 0.5rem;
    margin-top: 0.375rem;
  }

  label {
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--text-2);
  }

  input,
  textarea {
    width: 100%;
    padding: 0.875rem 1rem;
    border: 0;
    border-radius: 1.125rem;
    background: var(--panel);
    color: var(--text);
    font-family: var(--ui);
    font-size: 1rem;
    line-height: 1.45;
  }

  input {
    min-height: 3.25rem;
  }

  textarea {
    height: 11.75rem;
    resize: none;
  }

  .file {
    min-height: var(--target);
    padding: 0.75rem 1rem;
  }

  .hint {
    margin: 0.125rem 0 0;
    color: var(--text-3);
    font-family: var(--ui);
    font-size: 0.8125rem;
    line-height: 1.5;
  }

  .error {
    margin: 0;
    color: var(--danger);
    font-size: 0.875rem;
  }

  .ghost,
  .chalk {
    min-height: 3rem;
    padding: 0 1rem;
    border: 0;
    border-radius: 999px;
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .ghost {
    flex: 1;
    background: transparent;
    color: var(--text);
    box-shadow: inset 0 0 0 1px var(--line);
  }

  .chalk {
    flex: 1.5;
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .ghost:disabled,
  .chalk:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  @media (min-width: 40rem) {
    textarea {
      height: 10.625rem;
    }

    .ghost,
    .chalk {
      flex: none;
      padding: 0 1.625rem;
    }
  }
</style>

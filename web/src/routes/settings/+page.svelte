<script lang="ts">
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import { onMount } from 'svelte';
  import { resolve } from '$app/paths';
  import { api, messageOf, type Catalogue, type SystemInfo, type UpdateState } from '#lib/api.ts';
  import AppearanceSheet from '#lib/AppearanceSheet.svelte';
  import Confirm from '#lib/Confirm.svelte';
  import { appearance } from '#lib/appearance.svelte.ts';
  import { pillLabel, TYPEFACES } from '#lib/appearance.ts';
  import { entryLabel, entryNote, entryState, modelNote } from '#lib/voices.ts';
  import { resultLine, updateHeadline, watcherLine } from '#lib/update.ts';

  // Settings is the app's side of D20 (D42): the build stamp, the update handshake, the voice boxes and the
  // library's look. It never updates anything itself; it writes a note and the host does the work.
  let system = $state<SystemInfo | null>(null);
  let updates = $state<UpdateState | null>(null);
  let voices = $state<Catalogue[]>([]);
  let error = $state('');
  let busy = $state<'' | 'check' | 'apply'>('');
  let look = $state<HTMLDialogElement>();
  let confirm = $state<Confirm>();

  onMount(() => void load());

  async function load() {
    error = '';
    try {
      const [sys, upd, cat] = await Promise.all([
        api.getSystem(),
        api.getUpdate(),
        api.getVoices(),
      ]);
      system = sys;
      updates = upd;
      voices = cat.models;
    } catch (e) {
      error = messageOf(e);
    }
  }

  // While a request waits for the watcher, ask again so the result arrives without a reload.
  $effect(() => {
    if (!updates?.pending) return;
    const t = setTimeout(() => void refresh(), 5000);
    return () => clearTimeout(t);
  });

  async function refresh() {
    try {
      updates = await api.getUpdate();
    } catch {
      // A box in the middle of an update can be away for a moment; the next tick tries again.
    }
  }

  async function check() {
    busy = 'check';
    error = '';
    try {
      await api.checkUpdate();
      await refresh();
    } catch (e) {
      error = messageOf(e);
    } finally {
      busy = '';
    }
  }

  async function apply() {
    busy = 'apply';
    error = '';
    try {
      await api.applyUpdate();
      await refresh();
    } catch (e) {
      error = messageOf(e);
    } finally {
      busy = '';
    }
  }

  const typeface = $derived(
    TYPEFACES.find((t) => t.id === appearance.effective.typeface)?.label ?? '',
  );
</script>

<svelte:head>
  <title>Settings · Glimmer</title>
</svelte:head>

<main>
  <header>
    <a class="back" href={resolve('/')} aria-label="Back to the library">
      <ChevronLeft />
    </a>
    <h1>Settings</h1>
  </header>

  {#if error}
    <p class="note error" role="alert">{error}</p>
  {/if}

  <section aria-labelledby="build">
    <h2 id="build">This app</h2>
    <p class="fine">Version {system?.version ?? 'loading…'}</p>
    <a class="quiet" href={resolve('/')}>Go to the library</a>
  </section>

  <section aria-labelledby="updates">
    <h2 id="updates">Updates</h2>
    <p class="lead">{updates ? updateHeadline(updates) : 'Reading the update state.'}</p>
    {#if updates}
      <p class="fine">{watcherLine(updates)}</p>
      <p class="fine">{resultLine(updates.result)}</p>
      {#if updates.available}
        <p class="fine">
          Last checked {updates.available.checked_at}. Running {updates.available.current ||
            'an unknown version'}.
        </p>
      {/if}
      {#if updates.configured}
        <button
          class="quiet"
          disabled={busy !== '' || updates.pending}
          onclick={() => void check()}
        >
          {busy === 'check' ? 'Checking…' : 'Check for updates'}
        </button>
        {#if updates.available?.update_available}
          <button
            class="primary"
            disabled={busy !== '' || updates.pending}
            onclick={() => confirm?.showModal()}
          >
            Update now
          </button>
        {/if}
      {/if}
    {/if}
  </section>

  <section aria-labelledby="voices">
    <h2 id="voices">Voice boxes</h2>
    <p class="fine">The order they are tried in. The UI never names a machine.</p>
    {#each voices as model (model.id)}
      <p class="fine">{modelNote(model)}</p>
      {#each model.entries as e, i (e.name)}
        <div class="voice">
          <span class="who">
            <span class="name">{entryLabel(i, e)}</span>
            <span class="detail">{entryNote(model, e, i)}</span>
          </span>
          <span class="state" data-state={entryState(e)}>{entryState(e)}</span>
        </div>
      {/each}
      {#if model.voices_error}
        <p class="fine">The box could not say which voices it has. The default still works.</p>
      {/if}
    {/each}
  </section>

  <section aria-labelledby="look">
    <h2 id="look">Appearance</h2>
    <p class="fine">
      {pillLabel(appearance.effective.pill)} · {typeface} · {appearance.effective.text_size} px
    </p>
    <button class="quiet" onclick={() => look?.showModal()}>Change the look</button>
  </section>
</main>

<AppearanceSheet bind:dialog={look} />
<Confirm
  bind:this={confirm}
  title="Update now"
  body="Glimmer will fetch the newest image and restart. Updates are checked and applied by the box; the page may reload when it comes back."
  confirmLabel="Update"
  onconfirm={() => void apply()}
/>

<style>
  main {
    max-width: 40rem;
    margin: 0 auto;
    padding: 1.25rem var(--gutter) 4rem;
    display: grid;
    gap: 1.5rem;
    align-content: start;
  }

  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .back {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-left: -0.75rem;
    color: var(--text);
  }

  .back :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  h1 {
    font-family: var(--accent-face);
    font-weight: 400;
    font-size: 2.25rem;
  }

  section {
    display: grid;
    gap: 0.5rem;
    padding-top: 1rem;
    border-top: 1px solid var(--line);
  }

  h2 {
    margin: 0;
    font-family: var(--ui);
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--text-2);
  }

  .lead {
    margin: 0;
    font-size: 1rem;
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .fine {
    margin: 0;
    font-size: 0.8125rem;
    line-height: 1.45;
    color: var(--text-2);
  }

  .note {
    margin: 0;
    font-size: 0.875rem;
    color: var(--text-2);
  }

  .error {
    color: var(--danger);
  }

  .voice {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    min-height: 3rem;
    padding: 0.5rem 0;
    border-bottom: 1px solid var(--line);
  }

  .who {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 0.125rem;
  }

  .name {
    font-weight: 600;
  }

  .detail {
    font-size: 0.75rem;
    color: var(--text-2);
  }

  .state {
    flex: none;
    font-size: 0.75rem;
    color: var(--text-2);
  }

  .state[data-state='Online'] {
    color: var(--pill);
    font-weight: 600;
  }

  .quiet,
  .primary {
    min-height: 3rem;
    padding: 0 1.25rem;
    border-radius: 999px;
    font-family: var(--ui);
    font-weight: 600;
  }

  .quiet {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    justify-self: start;
    border: 1px solid var(--line);
    background: transparent;
    color: var(--text);
    text-decoration: none;
  }

  .primary {
    border: 0;
    background: var(--pill);
    color: var(--pill-ink);
  }

  button:disabled {
    opacity: 0.5;
  }
</style>

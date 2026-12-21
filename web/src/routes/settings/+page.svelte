<script lang="ts">
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import { onMount } from 'svelte';
  import { resolve } from '$app/paths';
  import { api, messageOf, type Catalogue, type SystemInfo, type UpdateState } from '#lib/api.ts';
  import AppearanceSheet from '#lib/AppearanceSheet.svelte';
  import Confirm from '#lib/Confirm.svelte';
  import { appearance } from '#lib/appearance.svelte.ts';
  import { pillColor, pillLabel, TYPEFACES } from '#lib/appearance.ts';
  import { checkedAgo, resultLine, updateHeadline, watcherLine } from '#lib/update.ts';
  import { entryLabel, entryNote, entryState } from '#lib/voices.ts';
  import { viewport } from '#lib/viewport.svelte.ts';

  // Settings is the app's side of D20 (D42): the build stamp, the update handshake, the voice boxes and the
  // library's look (D62, boards C4 and C15). It never updates anything itself; it writes a note and the host
  // does the work. The rail or the island is the way back, so there is no back arrow and no library link.
  let system = $state<SystemInfo | null>(null);
  let updates = $state<UpdateState | null>(null);
  let voices = $state<Catalogue[]>([]);
  let error = $state('');
  let busy = $state<'' | 'check' | 'apply'>('');
  let sheet = $state<HTMLDialogElement>();
  let confirm = $state<Confirm>();

  const laptop = $derived(viewport.layout === 'laptop');
  // The iPad has neither island nor rail, so Settings keeps one way back only on that width.
  const backDoor = $derived(viewport.settingsDoor === 'header');
  const effective = $derived(appearance.effective);
  const face = $derived(TYPEFACES.find((t) => t.id === effective.typeface) ?? TYPEFACES[0]!);
  const typefaceName = $derived(face.label === 'Atkinson' ? 'Atkinson Hyperlegible' : face.label);
  const checked = $derived(
    updates?.available?.checked_at ? checkedAgo(updates.available.checked_at, new Date()) : '',
  );
  const updateLine = $derived(
    !updates
      ? 'Reading the update state.'
      : laptop && checked
        ? `${updateHeadline(updates)} ${checked}`
        : updateHeadline(updates),
  );
  // The headline is the normal state; a silent watcher or a failed or skipped run is a note under it.
  const updateNotes = $derived.by(() => {
    if (!updates) return [];
    const notes: string[] = [];
    if (updates.configured && updates.watcher !== 'alive') notes.push(watcherLine(updates));
    if (updates.result && updates.result.status !== 'ok') notes.push(resultLine(updates.result));
    return notes;
  });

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
</script>

<svelte:head>
  <title>Settings · Glimmer</title>
</svelte:head>

<main class:laptop>
  <header>
    {#if backDoor}
      <a class="back" href={resolve('/')} aria-label="Back to the library">
        <ChevronLeft />
      </a>
    {/if}
    <h1>Settings</h1>
  </header>

  {#if error}
    <p class="error" role="alert">{error}</p>
  {/if}

  <div class="setgrid">
    <div class="col">
      <section class="card2 st" aria-label="Update">
        <span class="wellicon" aria-hidden="true"><RefreshCw /></span>
        <div class="ubody">
          <b>Version {system?.version ?? 'loading…'}</b>
          <p>{updateLine}</p>
          {#if updates?.configured}
            <div class="acts">
              {#if updates.available?.update_available}
                <button
                  class="btn chalk"
                  disabled={busy !== '' || updates.pending}
                  onclick={() => confirm?.showModal()}
                >
                  Update now
                </button>
              {/if}
              <button
                class="btn ghost"
                disabled={busy !== '' || updates.pending}
                onclick={() => void check()}
              >
                {busy === 'check' ? 'Checking…' : 'Check again'}
              </button>
            </div>
          {/if}
          {#each updateNotes as note (note)}
            <p class="subnote">{note}</p>
          {/each}
        </div>
      </section>

      <h2 class="gh" id="voices">Voice</h2>
      {#if voices.length === 0}
        <section class="card2" aria-labelledby="voices">
          <div class="gr">
            <div class="t">
              <b>Voice boxes</b>
              <small>Reading the voice boxes.</small>
            </div>
          </div>
        </section>
      {:else}
        {#each voices as model (model.id)}
          {#if model.entries.length > 0}
            <section class="card2" aria-labelledby="voices">
              {#each model.entries as e, i (e.name)}
                <div class="gr">
                  <span class="num">{i + 1}</span>
                  <div class="t">
                    <b>{entryLabel(i, e)}</b>
                    <small>{entryNote(model, e, i)}</small>
                  </div>
                  {#if entryState(e) === 'Asleep'}<span class="asleep">Asleep</span>{/if}
                </div>
              {/each}
            </section>
          {/if}
          {#if model.voices_error}
            <p class="fine">The box could not say which voices it has. The default still works.</p>
          {/if}
        {/each}
      {/if}
    </div>

    <div class="col">
      <h2 class="gh" id="look">Appearance</h2>
      <section class="card2" aria-labelledby="look">
        <!-- The live sample reads the same variables as the reading pane, so a colour is judged where it is used. -->
        <p class="sample" style="font-family: {face.stack}">
          Call me <span class="pill">Ishmael</span>. Some years ago,
          <span class="band">never mind how long precisely</span>.
        </p>
        <button class="gr look" onclick={() => sheet?.showModal()}>
          <span class="dot" style="background: {pillColor(effective.pill)}" aria-hidden="true"
          ></span>
          <span class="t">
            <b>{pillLabel(effective.pill)}, {typefaceName}, {effective.text_size} px</b>
          </span>
          <ChevronRight />
        </button>
      </section>
    </div>
  </div>
</main>

<AppearanceSheet bind:dialog={sheet} />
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
    padding: 1.25rem var(--gutter) 2rem;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
    align-content: start;
  }

  header {
    display: flex;
    align-items: center;
    height: 3.5rem;
  }

  h1 {
    margin: 0;
    font-family: var(--reading);
    font-size: 2rem;
    font-weight: 700;
    line-height: 1;
    letter-spacing: -0.01em;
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

  .error {
    margin: 0.5rem 0 0;
    color: var(--danger);
    font-size: 0.875rem;
  }

  .setgrid {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
    margin-top: 0.5rem;
  }

  .col {
    min-width: 0;
  }

  .card2 {
    border-radius: 1.5rem;
    background: var(--panel);
    box-shadow: inset 0 1px 0 var(--edge);
    overflow: hidden;
  }

  .gh {
    margin: 1.5rem 0.25rem 0.5rem;
    font-family: var(--reading);
    font-size: 1.1875rem;
    font-weight: 700;
    line-height: 1.2;
  }

  /* ---- the update card ------------------------------------------------------------------------------- */

  .st {
    display: flex;
    gap: 0.875rem;
    padding: 1.125rem;
  }

  .wellicon {
    flex: none;
    width: 2.75rem;
    height: 2.75rem;
    display: grid;
    place-items: center;
    border-radius: 0.875rem;
    background: var(--lift);
    color: var(--text);
  }

  .wellicon :global(svg) {
    width: 1.3125rem;
    height: 1.3125rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .ubody {
    flex: 1;
    min-width: 0;
  }

  .st b {
    display: block;
    font-family: var(--reading);
    font-size: 1.375rem;
    font-weight: 700;
    line-height: 1.15;
  }

  .st p {
    margin: 0.1875rem 0 0;
    color: var(--text-2);
    font-size: 0.875rem;
    line-height: 1.45;
  }

  .st .subnote {
    margin-top: 0.625rem;
    color: var(--text-3);
    font-size: 0.8125rem;
  }

  .acts {
    display: flex;
    gap: 0.625rem;
    margin-top: 0.875rem;
  }

  .btn {
    min-height: 3rem;
    padding: 0 1rem;
    border: 0;
    border-radius: 999px;
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .btn.chalk {
    flex: 1;
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .btn.ghost {
    background: transparent;
    color: var(--text);
    box-shadow: inset 0 0 0 1px var(--line);
  }

  button:disabled {
    opacity: 0.5;
  }

  /* ---- the voice rows and the appearance row --------------------------------------------------------- */

  .gr {
    width: 100%;
    min-height: 3.875rem;
    display: flex;
    align-items: center;
    gap: 0.875rem;
    padding: 0.5625rem 1rem;
    border: 0;
    background: transparent;
    color: var(--text);
    text-align: left;
    font-family: var(--ui);
  }

  .gr + .gr {
    border-top: 1px solid var(--line);
  }

  .gr .t {
    flex: 1;
    min-width: 0;
  }

  .gr b {
    display: block;
    font-size: 0.96875rem;
    font-weight: 600;
    line-height: 1.3;
  }

  .gr small {
    display: block;
    color: var(--text-3);
    font-size: 0.8125rem;
    line-height: 1.4;
  }

  .num {
    flex: none;
    width: 1.875rem;
    height: 1.875rem;
    display: grid;
    place-items: center;
    border-radius: 999px;
    background: var(--lift);
    color: var(--text-2);
    font-size: 0.875rem;
    font-weight: 500;
  }

  .asleep {
    flex: none;
    padding: 0.25rem 0.625rem;
    border-radius: 999px;
    background: var(--lift);
    color: var(--text-2);
    font-size: 0.8125rem;
    font-weight: 500;
  }

  .sample {
    margin: 0;
    padding: 0.875rem 1.125rem 0.5rem;
    color: var(--text-2);
    font-size: var(--text-size, 1.25rem);
    line-height: var(--line-height, 1.55);
  }

  .sample .band {
    background: var(--band);
    color: var(--text);
  }

  .sample .pill {
    margin-right: 0.1875rem;
    border-radius: 2px;
    background: var(--pill);
    color: var(--pill-ink);
    box-shadow: 0 0 0 3px var(--pill);
  }

  .look {
    cursor: pointer;
  }

  .look b {
    font-weight: 500;
  }

  .dot {
    flex: none;
    width: 1.625rem;
    height: 1.625rem;
    border-radius: 999px;
    box-shadow: inset 0 0 0 3px oklch(0 0 0 / 0.14);
  }

  .look :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    flex: none;
    color: var(--text-3);
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .fine {
    margin: 0.5rem 0.25rem 0;
    color: var(--text-3);
    font-size: 0.8125rem;
    line-height: 1.45;
  }

  /* ---- laptop: two columns instead of one narrow strip in empty space -------------------------------- */

  main.laptop {
    max-width: none;
    margin: 0;
    padding: 2.125rem 3.5rem 2rem;
  }

  .laptop header {
    height: auto;
  }

  .laptop h1 {
    font-size: 2.25rem;
  }

  .laptop .setgrid {
    grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
    gap: 1.375rem;
    align-items: start;
    margin-top: 0.5rem;
  }

  .laptop .col:last-child .gh {
    margin-top: 0.75rem;
  }

  .laptop .sample {
    padding: 1.375rem 1.375rem 0.875rem;
  }
</style>

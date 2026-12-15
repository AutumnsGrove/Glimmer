<script lang="ts">
  import { tick } from 'svelte';
  import { api, type ChapterNarration } from '#lib/api.ts';
  import { bookTotals, chapterComplete, hasUnnarrated, leftToRecord } from '#lib/chapters.ts';
  import { formatDuration } from '#lib/library.ts';
  import { formatMoney } from '#lib/money.ts';
  import { voiceInfo } from '#lib/voices.ts';
  import Confirm from './Confirm.svelte';
  import type { Player } from './player.svelte.ts';

  // The book's own tab (mockups/Book.dc.html): what the recording adds up to, and the two things she can ask of
  // the whole thing rather than of the chapter in front of her. One component behind the phone's sheet and the
  // laptop's rail, so the words are written once.
  let { player, onnavigate }: { player: Player; onnavigate?: () => void } = $props();

  let narration = $state<ChapterNarration[]>([]);
  let failed = $state(false);
  let ask = $state<Confirm>();
  let busy = $state(false);
  /** Whether the chain has a chapter entry at all, and whether she has asked to use it for this visit. */
  let paidVoice = $state(false);
  let paid = $state(false);
  let action = $state<'rest' | 'chapter'>('rest');

  /** Read when the tab appears, and again whenever the job it is watching stops running. */
  export async function reload() {
    if (!player.doc) return;
    failed = false;
    try {
      narration = (await api.getNarration(player.doc.id)).chapters;
    } catch {
      failed = true;
      return;
    }
    try {
      paidVoice = (await api.getSystem()).paid_voice;
    } catch {
      // Without the system answer the ordinary route still works; the paid option is simply not offered.
      paidVoice = false;
    }
  }

  const voiceName = $derived(voiceInfo(player.voice).name);
  const totals = $derived(bookTotals(narration));
  const left = $derived(leftToRecord(narration));
  const running = $derived(player.jobs.length > 0);
  const current = $derived(narration[player.chapter]);
  const recorded = $derived(
    totals.durationMs > 0 ? formatDuration(totals.durationMs) : 'Nothing yet',
  );
  const spent = $derived(formatMoney(totals.spentMicroUSD));
  const usingPaid = $derived(paid && paidVoice);
  const chapter = $derived(player.chapter + 1);
  const reRecording = $derived(chapterComplete(current));

  // The phone's sheet is read again every time it opens, but the laptop's rail stays on screen, so the tab
  // watches the job it started: when that job stops running, the figures and the primary row are read again.
  // Otherwise a finished book keeps offering "Narrate the rest" and the confirm leads to a job that does nothing.
  // Not `$state`: the effect writes it, and a value it both reads and writes would keep waking itself.
  let wasRunning = false;
  $effect(() => {
    if (wasRunning && !running) void reload();
    wasRunning = running;
  });

  /** One job's line: what it covers, how far it has got, and whether it is waiting on a voice. */
  function jobCover(job: { chapter: number | null }): string {
    return job.chapter === null ? 'The whole book' : `Chapter ${job.chapter + 1}`;
  }

  /**
   * The rest of a book is hours of synthesis and possibly money, so it is asked for rather than done on one tap.
   * A paid chapter is asked for too: it spends money on one chapter in one request. Stopping is the safe
   * direction and needs no question.
   */
  async function rest() {
    action = 'rest';
    await tick();
    ask?.showModal();
  }

  async function start() {
    onnavigate?.();
    await player.narrateRest(usingPaid);
    await reload();
  }

  async function stop(id: string) {
    busy = true;
    try {
      await player.stop(id);
      await reload();
    } finally {
      busy = false;
    }
  }

  async function record() {
    if (usingPaid) {
      action = 'chapter';
      await tick();
      ask?.showModal();
      return;
    }
    await recordNow();
  }

  async function recordNow() {
    busy = true;
    try {
      onnavigate?.();
      await player.recordChapter({ paid: usingPaid, fresh: reRecording });
      await reload();
    } finally {
      busy = false;
    }
  }

  async function confirm() {
    if (action === 'chapter') await recordNow();
    else await start();
  }
</script>

<div class="book">
  {#if failed}
    <p class="note" role="alert">
      What is recorded could not be read. Reading and listening still work.
    </p>
  {:else}
    <dl>
      <dt>Chapters</dt>
      <dd>{narration.length}</dd>
      <dt>Recorded</dt>
      <dd>{recorded}</dd>
      <dt>Left to record</dt>
      <dd>
        {#if left.chapters === 0}
          Nothing
        {:else}
          {left.sentences.toLocaleString('en-US')}
          {left.sentences === 1 ? 'sentence' : 'sentences'} in
          {left.chapters}
          {left.chapters === 1 ? 'chapter' : 'chapters'}
        {/if}
      </dd>
      {#if spent}
        <dt>Paid voice</dt>
        <dd>{spent}</dd>
      {/if}
    </dl>
  {/if}

  {#if running}
    <!-- What is actually happening, which used to be nothing at all: a whole-book job ran with no sign of it in
         the reader (#48). One row per job, because the queue runs two. -->
    <ul class="jobs">
      {#each player.jobs as job (job.id)}
        <li>
          <div class="what">
            <p class="cover">{jobCover(job)}</p>
            <p class="how">
              {#if job.state === 'queued' && job.retry_at}
                Waiting for a voice
              {:else if job.state === 'queued'}
                Queued
              {:else}
                {job.done.toLocaleString('en-US')} of {job.total.toLocaleString('en-US')} sentences
              {/if}
            </p>
            <div class="bar" aria-hidden="true">
              <span
                style={`width: ${job.total > 0 ? Math.round((job.done / job.total) * 100) : 0}%`}
              ></span>
            </div>
          </div>
          <button class="stop" disabled={busy} onclick={() => void stop(job.id)}>Stop</button>
        </li>
      {/each}
    </ul>
  {/if}

  {#if paidVoice && !running}
    <div class="paid-row">
      <div class="who">
        <p class="name">Use the paid voice</p>
        <p class="detail">Skips the free voice boxes · about $0.05 per audio hour</p>
      </div>
      <button
        class="switch"
        role="switch"
        aria-checked={paid}
        aria-label="Use the paid voice"
        onclick={() => (paid = !paid)}
      >
        <span class="state">{paid ? 'On' : 'Off'}</span>
        <span class="track"><span class="thumb"></span></span>
      </button>
    </div>
  {/if}

  <div class="acts">
    {#if !running && hasUnnarrated(narration)}
      <button class="primary" onclick={rest}>Narrate the rest in {voiceName}</button>
    {/if}

    <!-- Disabled while a job runs, and not only for tidiness: this row would become the job the player
         follows, and the Stop above it is driven by that one field, so pressing it would then stop the
         chapter and leave the whole book running with no way to stop it. -->
    <button class="second" disabled={busy || !player.doc || running} onclick={record}>
      {reRecording ? 'Re-narrate' : 'Record'} chapter {chapter} in {voiceName}
    </button>
  </div>

  <p class="fine">
    Audio is content-addressed, so anything already recorded is reused. Re-narrating a finished
    chapter records a new take and keeps the old one in the vault.
  </p>

  {#if player.error}
    <p class="note error" role="alert">{player.error}</p>
  {/if}
</div>

<Confirm
  bind:this={ask}
  title={action === 'chapter'
    ? `${reRecording ? 'Re-narrate' : 'Record'} chapter ${chapter} on the paid voice?`
    : 'Narrate the rest?'}
  body={action === 'chapter'
    ? reRecording
      ? `Chapter ${chapter} is recorded again whole through the paid voice, about $0.05 per audio hour. The old recording stays in the vault.`
      : `Chapter ${chapter} is recorded whole through the paid voice, about $0.05 per audio hour.`
    : `${left.chapters} ${left.chapters === 1 ? 'chapter' : 'chapters'} and ${left.sentences.toLocaleString('en-US')} ${left.sentences === 1 ? 'sentence' : 'sentences'} left, in ${voiceName}. ${usingPaid ? 'It records with the paid voice, about $0.05 per audio hour. ' : ''}It runs in the background and can take hours.`}
  confirmLabel={action === 'chapter' ? (reRecording ? 'Re-narrate' : 'Record') : 'Narrate'}
  onconfirm={() => void confirm()}
/>

<style>
  .book {
    display: grid;
    gap: 1rem;
    padding: 0.5rem 0.25rem 0;
  }

  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.5rem 0.75rem;
    margin: 0;
    font-family: var(--ui);
    font-size: 0.875rem;
  }

  dt {
    color: var(--text-2);
  }

  dd {
    margin: 0;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .acts {
    display: grid;
    gap: 0.5rem;
  }

  .jobs {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .jobs li {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem;
    border: 1px solid var(--line);
    border-radius: 1rem;
    background: var(--panel-2, transparent);
  }

  .what {
    flex: 1;
    min-width: 0;
  }

  .cover {
    margin: 0;
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 600;
  }

  .how {
    margin: 0.125rem 0 0;
    font-size: 0.75rem;
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
  }

  /* The same four-pixel line the shelf draws for how much of a book has been read. */
  .bar {
    height: 0.25rem;
    margin-top: 0.5rem;
    border-radius: 999px;
    background: var(--line);
    overflow: hidden;
  }

  .bar span {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: var(--pill);
  }

  .jobs .stop {
    flex: none;
    min-height: var(--target);
    padding: 0 1rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: transparent;
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 600;
  }

  button {
    min-height: var(--target);
    border-radius: 999px;
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }

  .primary {
    border: 0;
    background: var(--pill);
    color: var(--pill-ink);
  }

  /* Stopping is the safe direction: the same row, without the weight that invites a tap. */
  .stop {
    border: 1px solid var(--line);
    background: transparent;
    color: var(--text-2);
    font-weight: 500;
  }

  .second {
    border: 1px solid var(--line);
    background: transparent;
    color: var(--text);
  }

  button:disabled {
    opacity: 0.6;
  }

  .note,
  .fine {
    margin: 0;
    font-size: 0.8125rem;
    line-height: 1.45;
    color: var(--text-2);
  }

  .error {
    color: var(--danger);
  }

  .paid-row {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding-top: 0.25rem;
  }

  .paid-row .who {
    flex: 1;
    min-width: 0;
  }

  .paid-row .name {
    margin: 0;
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }

  .paid-row .detail {
    margin: 0.125rem 0 0;
    font-family: var(--ui);
    font-size: 0.75rem;
    color: var(--text-2);
  }

  .switch {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    min-height: var(--target);
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--text-2);
    font-size: 0.875rem;
    font-weight: 500;
  }

  .track {
    width: 3.25rem;
    height: 2rem;
    padding: 0.25rem;
    border: 2px solid var(--line);
    border-radius: 999px;
  }

  .thumb {
    display: block;
    width: 1.25rem;
    height: 1.25rem;
    border-radius: 50%;
    background: var(--text-3);
    transition: transform 0.15s;
  }

  .switch[aria-checked='true'] .track {
    border-color: var(--pill);
    background: var(--pill);
  }

  .switch[aria-checked='true'] .thumb {
    background: var(--pill-ink);
    transform: translateX(1.25rem);
  }
</style>

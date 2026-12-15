<script lang="ts">
  import type { Player } from './player.svelte.ts';

  // What the transport says while there is nothing to play yet, or while more is being read. Written once,
  // because the phone's bar and the laptop's panel both show it.
  let { player }: { player: Player } = $props();

  // The job covering the chapter on screen or the whole book. A job for another chapter is not this one: the
  // transport must not report it, and Listen has to stay available for the page she is on (#91 review).
  const job = $derived(player.job);
  const narrating = $derived(!!job && (job.state === 'queued' || job.state === 'running'));
  const waitingForVoice = $derived(job?.state === 'queued' && !!job.retry_at);
  // A job that covers more than the chapter on screen says so with its own counts: `narrated` of `chunks` is this
  // chapter, and a whole book's progress is not.
  const book = $derived(player.jobs.find((j) => j.chapter === null) ?? null);
</script>

{#if narrating}
  <p class="status" role="status">
    {#if !player.hasAudio}
      {#if waitingForVoice}
        The voice is not answering yet. Glimmer will keep trying.
      {:else}
        Getting the first sentences ready.
      {/if}
    {:else if book}
      Recording the rest of the book, {book.done.toLocaleString('en-US')} of
      {book.total.toLocaleString('en-US')} sentences.
    {:else if player.waiting}
      Waiting for the next sentences to be read.
    {:else}
      Reading ahead, {player.narrated} of {player.chunks} sentences ready.
    {/if}
  </p>
{:else if !player.hasAudio}
  <button class="listen" onclick={() => player.narrate()}>Listen</button>
{/if}

{#if player.error}
  <p class="error" role="alert">{player.error}</p>
{/if}

<style>
  .status,
  .error {
    margin: 0;
    font-size: 0.875rem;
    text-align: center;
  }

  .status {
    color: var(--text-2);
  }

  .error {
    color: var(--danger);
  }

  .listen {
    width: 100%;
    min-height: 3.5rem;
    border: 0;
    border-radius: 999px;
    background: var(--pill);
    color: var(--pill-ink);
    font-weight: 600;
    font-size: 1.0625rem;
  }
</style>

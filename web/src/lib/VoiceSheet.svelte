<script lang="ts">
  import X from '@lucide/svelte/icons/x';
  import { onMount } from 'svelte';
  import { api, type Catalogue } from '#lib/api.ts';
  import type { Player } from '#lib/player.svelte.ts';
  import { entryLabel, entryNote, entryState, offered, voiceInfo } from '#lib/voices.ts';

  let { player, dialog = $bindable() }: { player: Player; dialog?: HTMLDialogElement } = $props();

  const FEW = 4;

  let catalogue = $state<Catalogue | undefined>();
  let all = $state(false);
  let picked = $state('');

  onMount(async () => {
    try {
      const { models } = await api.getVoices();
      catalogue = models.find((m) => m.id === player.doc?.model) ?? models[0];
    } catch {
      // Without the catalogue the sheet still offers the voice she has, and says nothing is known of the rest.
    }
  });

  // Reopening starts from what is playing, not from a pick she abandoned.
  function opened() {
    picked = player.switchingTo ?? player.voice;
  }
  export function open() {
    opened();
    dialog?.showModal();
  }

  const voices = $derived(offered(catalogue, player.voice));
  const shown = $derived(all ? voices : voices.slice(0, FEW));
  const current = $derived(voiceInfo(player.voice));
  const choice = $derived(voiceInfo(picked || player.voice));
  const changed = $derived(picked !== '' && picked !== player.voice);

  function confirm() {
    if (changed) void player.setVoice(picked);
    dialog?.close();
  }
</script>

<dialog bind:this={dialog} aria-labelledby="voice-title">
  <div class="grip" aria-hidden="true"></div>
  <header>
    <h2 id="voice-title">Voice</h2>
    <button class="close" aria-label="Close" onclick={() => dialog?.close()}>
      <X />
    </button>
  </header>

  <div class="list" role="radiogroup" aria-label="Voice">
    {#each shown as v (v.id)}
      <button role="radio" aria-checked={picked === v.id} onclick={() => (picked = v.id)}>
        <span class="initial" aria-hidden="true">{v.name[0]}</span>
        <span class="who">
          <span class="name">{voiceInfo(v.id).name}</span>
          <span class="detail">
            {[v.detail, v.id === catalogue?.default_voice ? 'the default' : '']
              .filter(Boolean)
              .join(' · ')}
          </span>
        </span>
        <span class="radio" aria-hidden="true"></span>
      </button>
    {/each}
  </div>

  {#if voices.length > FEW}
    <button class="more" onclick={() => (all = !all)}>
      {all ? 'Show fewer' : `Show all ${voices.length} voices`}
    </button>
  {/if}

  {#if catalogue}
    <h3>Where it is voiced, in order</h3>
    <ul class="chain">
      {#each catalogue.entries as e, i (i)}
        <li>
          <span>
            <span class="name">{entryLabel(i, e)}</span>
            <span class="detail">{entryNote(catalogue, e, i)}</span>
          </span>
          {#if entryState(e) === 'Asleep'}<span class="state">Asleep</span>{/if}
        </li>
      {/each}
    </ul>
    {#if catalogue.voices_error}
      <p class="detail">
        The other voices cannot be listed right now. Heart and your current voice still work.
      </p>
    {/if}
  {/if}

  <p class="foot">
    A new voice renders new audio from here. What you have already heard stays as it was.
  </p>
  <button class="done" onclick={confirm}>
    {changed ? `Use ${choice.name}` : `Keep ${current.name}`}
  </button>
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
    gap: 0.5rem;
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

  h3 {
    margin: 0.75rem 0 0;
    padding-top: 1rem;
    border-top: 1px solid var(--line);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--text-2);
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

  .list {
    display: grid;
  }

  .list button {
    display: flex;
    align-items: center;
    gap: 1rem;
    min-height: 4.5rem;
    padding: 0.5rem 0;
    border: 0;
    background: transparent;
    text-align: left;
  }

  .initial {
    display: grid;
    place-items: center;
    flex: none;
    width: 3rem;
    height: 3rem;
    border-radius: 50%;
    background: var(--panel);
    font-weight: 600;
  }

  .who {
    flex: 1;
    display: grid;
  }

  .name {
    display: block;
    font-weight: 600;
  }

  .detail {
    display: block;
    margin: 0;
    font-size: 0.875rem;
    color: var(--text-2);
  }

  .radio {
    flex: none;
    width: 1.75rem;
    height: 1.75rem;
    border: 2px solid var(--text-3);
    border-radius: 50%;
  }

  .list button[aria-checked='true'] .radio {
    border-color: var(--chalk);
    background: var(--chalk);
    box-shadow: inset 0 0 0 0.3rem var(--raised);
  }

  .more {
    justify-self: start;
    min-height: var(--target);
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--text-2);
    font-size: 0.875rem;
  }

  .chain {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.75rem;
  }

  .chain li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
  }

  .state {
    padding: 0.25rem 0.625rem;
    border-radius: 999px;
    background: var(--lift);
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 500;
  }

  .foot {
    margin: 0.5rem 0 0;
    padding-top: 1rem;
    border-top: 1px solid var(--line);
    font-size: 0.875rem;
    color: var(--text-2);
  }

  .done {
    min-height: 3rem;
    border: 0;
    border-radius: 999px;
    background: var(--chalk);
    color: var(--chalk-ink);
    font-family: var(--ui);
    font-weight: 600;
  }
</style>

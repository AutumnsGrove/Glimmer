<script lang="ts">
  import Check from '@lucide/svelte/icons/check';
  import { appearance } from '#lib/appearance.svelte.ts';
  import {
    PILL_IDS,
    SIZE,
    SPACING,
    TYPEFACES,
    pillColor,
    pillLabel,
    type Typeface,
  } from '#lib/appearance.ts';
  import Sheet from './Sheet.svelte';

  let { dialog = $bindable() }: { dialog?: HTMLDialogElement } = $props();

  const look = $derived(appearance.effective);
  const own = $derived(appearance.own !== null);

  function done() {
    void appearance.flush();
    dialog?.close();
  }

  function percent(value: number, min: number, max: number): string {
    return `${((value - min) / (max - min)) * 100}%`;
  }
</script>

<Sheet bind:dialog title="Appearance" titleId="look-title" onclose={() => void appearance.flush()}>
  {#snippet footer()}
    <button class="done" onclick={done}>Done</button>
  {/snippet}

  <!-- The preview is the real highlight on the real reading surface, so a colour is judged where it is used. -->
  <!-- prettier-ignore -->
  <p class="preview">
    <span class="read">Call me Ishmael.</span>
    <span class="band">It is a way I have of <span class="word">driving</span> off the spleen.</span>
    Whenever I find myself growing grim.
  </p>

  <h3>Highlight color</h3>
  <div class="swatches" role="radiogroup" aria-label="Highlight color">
    {#each PILL_IDS as id (id)}
      <button
        role="radio"
        aria-checked={look.pill === id}
        aria-label={pillLabel(id)}
        onclick={() => appearance.edit({ pill: id })}
      >
        <span class="dot" class:on={look.pill === id} style="background: {pillColor(id)}">
          {#if look.pill === id}
            <Check />
          {/if}
        </span>
        <span class="swatch-name">{pillLabel(id)}</span>
      </button>
    {/each}
  </div>

  <div class="own">
    <div class="t">
      <p class="own-title">Only for this document</p>
      <p class="hint">
        {own ? 'On, only this document.' : 'Off, it applies to everything you read.'}
      </p>
    </div>
    <button
      class="switch"
      role="switch"
      aria-checked={own}
      aria-label="Only for this document"
      onclick={() => appearance.setOwn(!own)}
    >
      <span class="state">{own ? 'On' : 'Off'}</span>
      <span class="track"><span class="thumb"></span></span>
    </button>
  </div>

  <h3>Typeface</h3>
  <div class="faces" role="radiogroup" aria-label="Typeface">
    {#each TYPEFACES as face (face.id)}
      <button
        role="radio"
        aria-checked={look.typeface === face.id}
        style="font-family: {face.stack}"
        onclick={() => appearance.edit({ typeface: face.id as Typeface })}
      >
        {face.label}
      </button>
    {/each}
  </div>

  <label class="slider">
    <span class="row"><span>Text size</span><output>{look.text_size} px</output></span>
    <input
      type="range"
      min={SIZE.min}
      max={SIZE.max}
      step={SIZE.step}
      value={look.text_size}
      style="--pct: {percent(look.text_size, SIZE.min, SIZE.max)}"
      oninput={(e) => appearance.edit({ text_size: e.currentTarget.valueAsNumber })}
    />
  </label>

  <label class="slider">
    <span class="row"><span>Line spacing</span><output>{look.line_height.toFixed(1)}</output></span>
    <input
      type="range"
      min={SPACING.min}
      max={SPACING.max}
      step={SPACING.step}
      value={look.line_height}
      style="--pct: {percent(look.line_height, SPACING.min, SPACING.max)}"
      oninput={(e) =>
        appearance.edit({ line_height: Math.round(e.currentTarget.valueAsNumber * 10) / 10 })}
    />
  </label>

  {#if appearance.error}<p class="error" role="alert">{appearance.error}</p>{/if}
</Sheet>

<style>
  .preview {
    margin: 0;
    padding: 1rem 1.125rem;
    border-radius: 1.25rem;
    background: var(--bg);
    color: var(--text-2);
    box-shadow: inset 0 0 0 1px var(--line);
    font-family: var(--read-face, var(--reading));
    font-size: var(--text-size);
    line-height: var(--line-height);
  }

  .read {
    background: var(--read);
    color: var(--text-2);
  }

  .band {
    background: var(--band);
    color: var(--text);
  }

  .word {
    margin-right: 0.1875rem;
    border-radius: 2px;
    background: var(--pill);
    color: var(--pill-ink);
    box-shadow: 0 0 0 3px var(--pill);
  }

  h3 {
    margin: 0.25rem 0 -0.375rem;
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--text-2);
  }

  .swatches {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 0.25rem;
  }

  .swatches button {
    min-height: 3.875rem;
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 0.3125rem;
    padding: 0.25rem 0;
    border: 0;
    background: transparent;
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.78125rem;
    font-weight: 500;
  }

  .swatches button[aria-checked='true'] {
    color: var(--text);
  }

  .dot {
    width: 2.125rem;
    height: 2.125rem;
    display: grid;
    place-items: center;
    border-radius: 50%;
    box-shadow: inset 0 0 0 3px oklch(0 0 0 / 0.12);
  }

  .dot.on {
    outline: 2px solid var(--chalk);
    outline-offset: 3px;
  }

  .dot :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    color: var(--pill-ink);
    fill: none;
    stroke: currentColor;
    stroke-width: 2.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .own {
    display: flex;
    align-items: center;
    gap: 0.875rem;
    padding: 0.75rem 1rem;
    border-radius: 1.125rem;
    background: var(--panel);
  }

  .own .t {
    flex: 1;
    min-width: 0;
  }

  .own p {
    margin: 0;
  }

  .own-title {
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }

  .hint {
    margin-top: 0.125rem;
    color: var(--text-3);
    font-family: var(--ui);
    font-size: 0.8125rem;
    line-height: 1.4;
  }

  .switch {
    flex: none;
    min-height: var(--target);
    display: flex;
    align-items: center;
    gap: 0.625rem;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 500;
  }

  .track {
    position: relative;
    width: 3.25rem;
    height: 1.875rem;
    border-radius: 999px;
    background: var(--lift);
  }

  .thumb {
    position: absolute;
    left: 0.25rem;
    top: 0.25rem;
    width: 1.375rem;
    height: 1.375rem;
    border-radius: 50%;
    background: var(--text-2);
    transition: transform 0.15s;
  }

  .switch[aria-checked='true'] .track {
    background: var(--chalk);
  }

  .switch[aria-checked='true'] .thumb {
    background: var(--chalk-ink);
    transform: translateX(1.375rem);
  }

  .faces {
    display: flex;
    gap: 0.5rem;
  }

  .faces button {
    flex: 1;
    min-height: 2.875rem;
    border: 0;
    border-radius: 999px;
    background: var(--panel);
    color: var(--text-2);
    font-size: 1rem;
  }

  .faces button[aria-checked='true'] {
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .slider {
    display: grid;
    gap: 0.125rem;
  }

  .row {
    display: flex;
    justify-content: space-between;
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 500;
  }

  output {
    color: var(--text);
  }

  input[type='range'] {
    width: 100%;
    height: var(--target);
    margin: 0;
    appearance: none;
    background: transparent;
  }

  input[type='range']::-webkit-slider-runnable-track {
    height: 4px;
    border-radius: 999px;
    background: linear-gradient(to right, var(--chalk) 0 var(--pct), var(--lift) var(--pct) 100%);
  }

  input[type='range']::-webkit-slider-thumb {
    appearance: none;
    width: 1rem;
    height: 1rem;
    margin-top: -6px;
    border: 0;
    border-radius: 50%;
    background: var(--chalk);
    box-shadow: 0 2px 6px oklch(0 0 0 / 0.5);
  }

  input[type='range']::-moz-range-track {
    height: 4px;
    border-radius: 999px;
    background: linear-gradient(to right, var(--chalk) 0 var(--pct), var(--lift) var(--pct) 100%);
  }

  input[type='range']::-moz-range-thumb {
    width: 1rem;
    height: 1rem;
    border: 0;
    border-radius: 50%;
    background: var(--chalk);
    box-shadow: 0 2px 6px oklch(0 0 0 / 0.5);
  }

  .error {
    margin: 0;
    color: var(--danger);
    font-size: 0.875rem;
  }

  .done {
    flex: 1;
    min-height: 3rem;
    border: 0;
    border-radius: 999px;
    background: var(--chalk);
    color: var(--chalk-ink);
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }
</style>

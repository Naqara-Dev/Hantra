<script lang="ts">
  import { fade } from 'svelte/transition'
  import Logo from './Logo.svelte'
  let { label = '' }: { label?: string } = $props()
</script>

<div class="splash" out:fade={{ duration: 280 }} aria-busy="true" aria-live="polite">
  <div class="drag" aria-hidden="true"></div>
  <div class="mark"><Logo size={64} animate /></div>
  <div class="word">Hantra</div>
  <div class="track" aria-hidden="true"><span></span></div>
  {#if label}<p class="visually-hidden">{label}</p>{/if}
</div>

<style>
  .splash {
    position: fixed; inset: 0; z-index: 100;
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 18px;
    background: radial-gradient(120% 80% at 50% 40%, color-mix(in srgb, var(--signal) 7%, var(--bg)) 0%, var(--bg) 60%);
  }
  .drag { position: absolute; inset: 0 0 auto 0; height: 40px; --wails-draggable: drag; }
  .mark { filter: drop-shadow(0 10px 24px rgba(200, 150, 0, 0.28)); }
  .word { font-size: 22px; font-weight: 600; letter-spacing: -0.03em; opacity: 0; animation: rise 500ms 700ms cubic-bezier(0.2, 0.8, 0.2, 1) forwards; }
  .track { width: 120px; height: 2px; border-radius: 2px; background: var(--line); overflow: hidden; opacity: 0; animation: rise 400ms 900ms forwards; }
  .track span { display: block; width: 36%; height: 100%; border-radius: 2px; background: var(--signal); animation: run 1.1s 900ms cubic-bezier(0.45, 0, 0.2, 1) infinite; }
  @keyframes rise { from { opacity: 0; transform: translateY(6px); } to { opacity: 1; transform: none; } }
  @keyframes run { from { transform: translateX(-110%); } to { transform: translateX(310%); } }
</style>

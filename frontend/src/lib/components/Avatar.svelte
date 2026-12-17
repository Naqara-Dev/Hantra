<script lang="ts">
  // A small monogram tile that tells projects and servers apart at a glance.
  // The color comes from the name, so it stays the same everywhere.
  // When src (a favicon) is given and loads, it replaces the monogram.
  let { name, size = 28, src = '' }: { name: string; size?: number; src?: string } = $props()
  let broken = $state(false)
  $effect(() => {
    src
    broken = false
  })

  const HUES = ['#4f8ff7', '#a77bf3', '#2fb8a6', '#e7a33e', '#ef6b8a', '#5fb85a', '#7d8cf5', '#e8794a', '#3ba7d9', '#c46fd8']

  function initials(s: string) {
    const words = s.trim().split(/[\s_\-./]+/).filter(Boolean)
    if (!words.length) return '?'
    if (words.length === 1) return [...words[0]][0].toUpperCase()
    return ([...words[0]][0] + [...words[1]][0]).toUpperCase()
  }

  function hue(s: string) {
    let h = 0
    for (const ch of s.toLowerCase()) h = (h * 31 + ch.codePointAt(0)!) >>> 0
    return HUES[h % HUES.length]
  }

  const label = $derived(initials(name))
</script>

{#if src && !broken}
  <span class="av img" style="--s: {size}px" aria-hidden="true"><img {src} alt="" onerror={() => (broken = true)} draggable="false" /></span>
{:else}
  <span class="av" class:two={label.length > 1} style="--c: {hue(name)}; --s: {size}px" aria-hidden="true">{label}</span>
{/if}

<style>
  .av {
    flex: none;
    display: inline-grid;
    place-items: center;
    width: var(--s);
    height: var(--s);
    border-radius: calc(var(--s) * 0.27);
    background: color-mix(in srgb, var(--c) 20%, var(--surface));
    color: color-mix(in srgb, var(--c) 78%, white);
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--c) 26%, transparent);
    font-size: calc(var(--s) * 0.46);
    font-weight: 650;
    line-height: 1;
    letter-spacing: -0.01em;
    user-select: none;
  }
  .img { background: var(--raised); box-shadow: inset 0 0 0 1px var(--line); overflow: hidden; }
  .img img { width: 70%; height: 70%; object-fit: contain; }
  .two { font-size: calc(var(--s) * 0.38); letter-spacing: 0; }
  :global([data-theme='light']) .av { color: color-mix(in srgb, var(--c) 82%, black); background: color-mix(in srgb, var(--c) 14%, white); }
</style>

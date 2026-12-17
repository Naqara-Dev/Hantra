<script lang="ts">
  // The Hantra mark: an H whose crossbar is a route, with a parcel on it.
  let { size = 22, animate = false }: { size?: number; animate?: boolean } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 32 32" class:animate aria-hidden="true">
  <defs>
    <linearGradient id="hantra-g" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#f7d04f" />
      <stop offset="1" stop-color="#e9b31c" />
    </linearGradient>
  </defs>
  <rect class="tile" x="1" y="1" width="30" height="30" rx="8.5" fill="url(#hantra-g)" />
  <path class="post l" d="M10.5 9v14" />
  <path class="post r" d="M21.5 9v14" />
  <path class="bar" d="M10.5 16h11" />
  <circle class="parcel" cx="16" cy="16" r="1.55" />
</svg>

<style>
  svg { flex: none; display: block; }
  path { stroke: #1a1608; stroke-width: 3.3; stroke-linecap: round; fill: none; }
  .parcel { fill: #f7d04f; }

  .animate .tile { animation: tile 520ms cubic-bezier(0.2, 0.8, 0.2, 1) both; transform-origin: center; }
  .animate .post { stroke-dasharray: 15; stroke-dashoffset: 15; animation: draw 420ms 260ms cubic-bezier(0.6, 0, 0.2, 1) forwards; }
  .animate .post.r { animation-delay: 360ms; }
  .animate .bar { stroke-dasharray: 12; stroke-dashoffset: 12; animation: draw 360ms 620ms cubic-bezier(0.6, 0, 0.2, 1) forwards; }
  .animate .parcel { opacity: 0; animation: parcel 1400ms 900ms cubic-bezier(0.45, 0, 0.2, 1) infinite; }

  @keyframes tile { from { transform: scale(0.82); opacity: 0; } }
  @keyframes draw { to { stroke-dashoffset: 0; } }
  @keyframes parcel {
    0% { opacity: 0; transform: translateX(-5.5px); }
    15% { opacity: 1; }
    85% { opacity: 1; }
    100% { opacity: 0; transform: translateX(5.5px); }
  }
  @media (prefers-reduced-motion: reduce) {
    .animate .post, .animate .bar { stroke-dashoffset: 0; animation: none; }
    .animate .parcel { opacity: 1; animation: none; }
  }
</style>

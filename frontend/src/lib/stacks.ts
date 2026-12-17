// Mirror of detect.Stacks (internal/detect/stacks.go): the templates Hantra
// can generate, grouped the way the picker shows them. A Go test keeps the
// keys in sync.

export type Stack = { key: string; group: string; pm: boolean }

export const stacks: Stack[] = [
  { key: 'nextjs', group: 'node', pm: true },
  { key: 'nuxt', group: 'node', pm: true },
  { key: 'sveltekit', group: 'node', pm: true },
  { key: 'astro-ssr', group: 'node', pm: true },
  { key: 'remix', group: 'node', pm: true },
  { key: 'solidstart', group: 'node', pm: true },
  { key: 'angular-ssr', group: 'node', pm: true },
  { key: 'nestjs', group: 'node', pm: true },
  { key: 'node', group: 'node', pm: true },
  { key: 'bun', group: 'node', pm: false },
  { key: 'deno', group: 'node', pm: false },
  { key: 'vite', group: 'static', pm: true },
  { key: 'angular', group: 'static', pm: true },
  { key: 'cra', group: 'static', pm: true },
  { key: 'gatsby', group: 'static', pm: true },
  { key: 'docusaurus', group: 'static', pm: true },
  { key: 'astro', group: 'static', pm: true },
  { key: 'sveltekit-static', group: 'static', pm: true },
  { key: 'static', group: 'static', pm: false },
  { key: 'django', group: 'python', pm: false },
  { key: 'fastapi', group: 'python', pm: false },
  { key: 'flask', group: 'python', pm: false },
  { key: 'python', group: 'python', pm: false },
  { key: 'go', group: 'compiled', pm: false },
  { key: 'rust', group: 'compiled', pm: false },
  { key: 'spring', group: 'compiled', pm: false },
  { key: 'java', group: 'compiled', pm: false },
  { key: 'dotnet', group: 'compiled', pm: false },
  { key: 'laravel', group: 'scripting', pm: false },
  { key: 'php', group: 'scripting', pm: false },
  { key: 'rails', group: 'scripting', pm: false },
  { key: 'ruby', group: 'scripting', pm: false },
  { key: 'phoenix', group: 'scripting', pm: false },
  { key: 'elixir', group: 'scripting', pm: false },
]

export const stackGroups = ['node', 'static', 'python', 'compiled', 'scripting'] as const

export const usesPM = (key: string) => stacks.some((s) => s.key === key && s.pm)
export const isStack = (key: string) => stacks.some((s) => s.key === key)

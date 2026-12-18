// Cleans up what people paste as a repository address: a browser link, a
// whole "git clone" command, or a URL without https://. A branch in a
// browser link (…/tree/main) comes back separately.

export interface RepoRef {
  url: string
  branch: string
}

const scp = /^[\w.-]+@[^:/\s]+:/

export function cleanRepoUrl(input: string): RepoRef {
  let s = input.trim()
  if (!s) return { url: '', branch: '' }

  // "git clone --depth 1 https://… folder": keep the address only.
  if (/^git\s+clone\s/i.test(s)) {
    const parts = s.split(/\s+/).slice(2)
    s = parts.find((p) => !p.startsWith('-') && (p.includes('://') || scp.test(p) || /^[\w.-]+\.[a-z]{2,}\//i.test(p))) ?? s
  }
  if (scp.test(s) && !s.includes('://')) return { url: s, branch: '' }

  // github.com/team/app
  if (!s.includes('://') && /^[\w-]+(\.[\w-]+)+(:\d+)?\//.test(s)) s = 'https://' + s

  let u: URL
  try {
    u = new URL(s)
  } catch {
    return { url: s, branch: '' }
  }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') return { url: s, branch: '' }

  const segs = u.pathname.split('/').filter(Boolean)
  let branch = ''
  let keep = segs.length
  const host = u.hostname.toLowerCase()
  if (host === 'github.com' || host === 'codeberg.org' || host === 'bitbucket.org' || host.startsWith('gitea.')) {
    // /team/app/tree/main, /team/app/blob/main/x, /team/app/src/branch/main, /team/app/pull/3
    if (segs.length > 2) {
      keep = 2
      if (['tree', 'blob', 'src'].includes(segs[2])) branch = segs[3] === 'branch' ? (segs[4] ?? '') : (segs[3] ?? '')
    }
  } else if (host === 'gitlab.com' || host.includes('gitlab')) {
    // /group/sub/app/-/tree/main
    const i = segs.indexOf('-')
    if (i >= 2) {
      if (segs[i + 1] === 'tree' || segs[i + 1] === 'blob') branch = segs[i + 2] ?? ''
      keep = i
    }
  }
  const path = segs.slice(0, keep).join('/')
  u.pathname = '/' + path
  u.search = ''
  u.hash = ''
  return { url: u.toString().replace(/\/$/, ''), branch: decodeURIComponent(branch) }
}

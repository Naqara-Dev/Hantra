// Fails when the catalogs drift apart, a key used in code is missing,
// copy contains an em or en dash, or a .svelte file has literal UI text.
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'

const root = new URL('..', import.meta.url).pathname
const en = JSON.parse(readFileSync(join(root, 'messages/en.json'), 'utf8'))
const id = JSON.parse(readFileSync(join(root, 'messages/id.json'), 'utf8'))
const problems = []

for (const k of Object.keys(en)) if (!(k in id)) problems.push(`id.json is missing ${k}`)
for (const k of Object.keys(id)) if (!(k in en)) problems.push(`en.json is missing ${k}`)
for (const [name, cat] of [['en', en], ['id', id]]) {
  for (const [k, v] of Object.entries(cat)) {
    if (/[\u2013\u2014]/.test(v)) problems.push(`${name}.json ${k} contains a dash character`)
    const want = new Set((en[k] ?? '').match(/\{\w+\}/g) ?? [])
    const got = new Set(v.match(/\{\w+\}/g) ?? [])
    if ([...want].some((p) => !got.has(p))) problems.push(`${name}.json ${k} drops a placeholder`)
  }
}

function walk(dir, out = []) {
  for (const f of readdirSync(dir)) {
    const p = join(dir, f)
    if (statSync(p).isDirectory()) walk(p, out)
    else if (/\.(svelte|ts)$/.test(f)) out.push(p)
  }
  return out
}

// Names that read the same in every language.
const PROPER = new Set(['Hantra', 'Docker', 'Naqara Dev', 'English', 'Bahasa Indonesia', 'AES-256-GCM', 'Argon2id'])

const files = walk(join(root, 'src'))
for (const file of files) {
  const src = readFileSync(file, 'utf8')
  const rel = relative(root, file)
  if (/[\u2013\u2014]/.test(src)) problems.push(`${rel}: contains an em or en dash`)
  for (const m of src.matchAll(/\bt\(\s*'([^']+)'/g)) {
    if (!(m[1] in en)) problems.push(`${rel}: unknown key ${m[1]}`)
  }
  for (const m of src.matchAll(/\btk\(\s*`([a-zA-Z.]+)\$\{/g)) {
    if (!Object.keys(en).some((k) => k.startsWith(m[1]))) problems.push(`${rel}: no keys for prefix ${m[1]}`)
  }
  if (file.endsWith('.svelte')) {
    let markup = src
      .replace(/<script[\s\S]*?<\/script>/g, '')
      .replace(/<style[\s\S]*?<\/style>/g, '')
      .replace(/<!--[\s\S]*?-->/g, '')
    // Strip expressions from the inside out so nested braces disappear too.
    for (let prev = ''; prev !== markup; ) {
      prev = markup
      markup = markup.replace(/\{[^{}]*\}/g, '')
    }
    for (const m of markup.matchAll(/>([^<>]*[A-Za-z]{2,}[^<>]*)</g)) {
      const text = m[1].trim()
      if (text && !PROPER.has(text)) {
        problems.push(`${rel}: literal text "${text.slice(0, 40)}"`)
      }
    }
  }
}

if (problems.length) {
  console.error(problems.join('\n'))
  console.error(`\n${problems.length} i18n problem(s)`)
  process.exit(1)
}
console.log(`i18n ok: ${Object.keys(en).length} keys in en and id`)

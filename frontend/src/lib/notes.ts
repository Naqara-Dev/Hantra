// Release notes are a little markdown. This turns the parts Hantra's
// changelog uses into plain data the dialog renders as elements, so text
// from the network is never treated as HTML.

export type Inline = { kind: 'text' | 'code' | 'bold'; text: string } | { kind: 'link'; text: string; href: string }
export type Block = { kind: 'heading' | 'para'; parts: Inline[] } | { kind: 'list'; items: Inline[][] }

const inlineRe = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\((https:\/\/[^)\s]+)\)/g

export function inline(s: string): Inline[] {
  const out: Inline[] = []
  let last = 0
  for (const m of s.matchAll(inlineRe)) {
    if (m.index! > last) out.push({ kind: 'text', text: s.slice(last, m.index) })
    if (m[1] !== undefined) out.push({ kind: 'code', text: m[1] })
    else if (m[2] !== undefined) out.push({ kind: 'bold', text: m[2] })
    else out.push({ kind: 'link', text: m[3], href: m[4] })
    last = m.index! + m[0].length
  }
  if (last < s.length) out.push({ kind: 'text', text: s.slice(last) })
  return out
}

export function parseNotes(md: string): Block[] {
  const blocks: Block[] = []
  let para: string[] = []
  let list: Inline[][] | null = null
  const flush = () => {
    if (para.length) blocks.push({ kind: 'para', parts: inline(para.join(' ')) })
    para = []
    if (list) blocks.push({ kind: 'list', items: list })
    list = null
  }
  let fence = false
  for (const raw of md.replace(/\r\n/g, '\n').split('\n')) {
    const line = raw.trim()
    if (line.startsWith('```')) {
      fence = !fence
      continue
    }
    if (fence) continue
    const h = line.match(/^#{1,6}\s+(.*)$/)
    const li = line.match(/^[-*]\s+(.*)$/)
    if (!line) flush()
    else if (h) {
      flush()
      blocks.push({ kind: 'heading', parts: inline(h[1]) })
    } else if (li) {
      if (para.length) flush()
      ;(list ??= []).push(inline(li[1]))
    } else if (list && raw.startsWith('  ')) {
      // A wrapped list item continues on the next line.
      list[list.length - 1].push({ kind: 'text', text: ' ' }, ...inline(line))
    } else {
      if (list) flush()
      para.push(line)
    }
  }
  flush()
  return blocks
}

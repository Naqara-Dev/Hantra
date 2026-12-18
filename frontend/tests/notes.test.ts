import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parseNotes, inline } from '../src/lib/notes.ts'

test('parses the changelog subset', () => {
  const md = "### Adding a project\n- Type a **path**.\n- Paste a link\n  from the browser.\n\nRead [the docs](https://example.com/docs) or `hantra update`.\n\n```sh\ncurl x\n```"
  assert.deepEqual(parseNotes(md), [
    { kind: 'heading', parts: [{ kind: 'text', text: 'Adding a project' }] },
    { kind: 'list', items: [
      [{ kind: 'text', text: 'Type a ' }, { kind: 'bold', text: 'path' }, { kind: 'text', text: '.' }],
      [{ kind: 'text', text: 'Paste a link' }, { kind: 'text', text: ' ' }, { kind: 'text', text: 'from the browser.' }],
    ] },
    { kind: 'para', parts: [
      { kind: 'text', text: 'Read ' }, { kind: 'link', text: 'the docs', href: 'https://example.com/docs' },
      { kind: 'text', text: ' or ' }, { kind: 'code', text: 'hantra update' }, { kind: 'text', text: '.' },
    ] },
  ])
})

test('keeps HTML and unsafe links as text', () => {
  assert.deepEqual(inline('<img src=x onerror=alert(1)> [x](javascript:alert(1))'), [
    { kind: 'text', text: '<img src=x onerror=alert(1)> [x](javascript:alert(1))' },
  ])
})

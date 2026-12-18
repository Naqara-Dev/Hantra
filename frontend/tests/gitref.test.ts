import { test } from 'node:test'
import assert from 'node:assert/strict'
import { cleanRepoUrl } from '../src/lib/gitref.ts'

test('cleans pasted repository addresses', () => {
  const cases: [string, string, string][] = [
    ['https://github.com/team/app.git', 'https://github.com/team/app.git', ''],
    ['  https://github.com/team/app/  ', 'https://github.com/team/app', ''],
    ['github.com/team/app', 'https://github.com/team/app', ''],
    ['https://github.com/team/app/tree/develop', 'https://github.com/team/app', 'develop'],
    ['https://github.com/team/app/blob/main/src/index.ts', 'https://github.com/team/app', 'main'],
    ['https://github.com/team/app/pull/12', 'https://github.com/team/app', ''],
    ['https://github.com/team/app?tab=readme', 'https://github.com/team/app', ''],
    ['git clone https://github.com/team/app.git', 'https://github.com/team/app.git', ''],
    ['git clone --depth 1 git@github.com:team/app.git my-dir', 'git@github.com:team/app.git', ''],
    ['git@github.com:team/app.git', 'git@github.com:team/app.git', ''],
    ['https://gitlab.com/group/sub/app/-/tree/release', 'https://gitlab.com/group/sub/app', 'release'],
    ['https://gitlab.com/group/sub/app', 'https://gitlab.com/group/sub/app', ''],
    ['https://bitbucket.org/team/app/src/main/', 'https://bitbucket.org/team/app', 'main'],
    ['https://git.kantor.co.id/team/app.git', 'https://git.kantor.co.id/team/app.git', ''],
    ['https://codeberg.org/team/app/src/branch/main', 'https://codeberg.org/team/app', 'main'],
    ['ssh://git@host:2222/team/app.git', 'ssh://git@host:2222/team/app.git', ''],
    ['', '', ''],
  ]
  for (const [input, url, branch] of cases) {
    assert.deepEqual(cleanRepoUrl(input), { url, branch }, input)
  }
})

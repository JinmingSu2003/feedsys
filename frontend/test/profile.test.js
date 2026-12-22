import assert from 'node:assert/strict'
import test from 'node:test'
import { getProfile, normalizeVideo } from '../src/api.js'

const profile = {
  account: { id: 7, username: '山野' },
  follower_count: 9, following_count: 3, video_count: 1, total_likes: 42,
  videos: [{ id: 8, author_id: 7, username: '山野', play_url: '/work.mp4', like_counts: 42 }],
}

test('feed author links load the public profile without credentials and normalize works', async (t) => {
  globalThis.window = { location: { origin: 'https://example.test' } }
  t.after(() => { delete globalThis.window })
  const signal = new AbortController().signal
  const { authorID } = normalizeVideo({ author: { id: 7, username: '山野' } })
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(path, '/account/profile/7')
    assert.equal(options.method, 'GET')
    assert.equal(options.signal, signal)
    assert.equal(options.headers.has('Authorization'), false)
    return Response.json(profile)
  })
  const data = await getProfile({ authorID, token: 'private', signal })
  assert.equal(data.videos[0].authorID, authorID)
  assert.equal(data.videos[0].playURL, 'https://example.test/work.mp4')
  assert.equal(data.videos[0].count, 42)
})

test('my profile still uses the signed-in endpoint and supports an empty grid', async (t) => {
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(path, '/account/profile')
    assert.equal(options.headers.get('Authorization'), 'Bearer private')
    return Response.json({ ...profile, videos: [], video_count: 0, total_likes: 0 })
  })
  assert.deepEqual((await getProfile({ token: 'private' })).videos, [])
})

test('wrong author and malformed profile counters are rejected', async (t) => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => Response.json(profile))
  await assert.rejects(getProfile({ authorID: 8 }), /加载失败/)
  fetch.mock.mockImplementationOnce(async () => Response.json({ ...profile, total_likes: -1 }))
  await assert.rejects(getProfile({ authorID: 7 }), /加载失败/)
})

import assert from 'node:assert/strict'
import test from 'node:test'
import { searchVideos } from '../src/api.js'

const cursor = { score: 0, create_time: 0, id: '9223372036854775807' }

test('video search uses GET, encodes keywords and round-trips the entire cursor', async (t) => {
  const origin = 'https://example.test'
  globalThis.window = { location: { origin } }
  t.after(() => { delete globalThis.window })
  const signal = new AbortController().signal
  const keyword = '中文 C++ & #1?'
  const requests = []
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(options.method, 'GET')
    assert.equal(options.signal, signal)
    assert.equal(options.body, undefined)
    const url = new URL(path, origin)
    assert.equal(url.pathname, '/video/search')
    assert.equal(url.searchParams.get('keyword'), keyword)
    assert.equal(url.searchParams.get('limit'), '20')
    requests.push(url.searchParams.get('cursor'))
    if (requests.length === 1) return Response.json({ videos: [], has_more: true, next_cursor: cursor })
    return Response.json({ videos: [
      { id: 3, username: '影流', author_id: 5, like_counts: 9, play_url: '/a.mp4', cover_url: '/a.jpg' },
    ], has_more: false })
  })
  const first = await searchVideos('  ' + keyword + ' ', { signal })
  const last = await searchVideos(keyword, { cursor: first.cursor, signal })
  assert.deepEqual(requests, [null, JSON.stringify(cursor)])
  assert.equal(last.cursor, null)
  const [video] = last.videos
  assert.equal(video.author, '影流')
  assert.equal(video.authorID, 5)
  assert.equal(video.count, 9)
  assert.equal(video.playURL, origin + '/a.mp4')
  assert.equal(video.coverURL, origin + '/a.jpg')
})

test('incomplete or repeated cursors cannot start a pagination loop', async (t) => {
  let next
  t.mock.method(globalThis, 'fetch', async () => Response.json({ videos: [], has_more: true, next_cursor: next }))
  for (next of [undefined, cursor, { ...cursor, id: 123 }, { ...cursor, score: -1 }, { id: '5', score: 1 }]) {
    await assert.rejects(searchVideos('关键词', { cursor }), /翻页失败/)
  }
})

test('unavailable search and malformed results are distinct from no matches', async (t) => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => Response.json({ video_list: [] }))
  fetch.mock.mockImplementationOnce(async () =>
    Response.json({ code: 'SEARCH_UNAVAILABLE', error: '搜索暂不可用' }, { status: 503 }))
  await assert.rejects(searchVideos('关键词'), { status: 503, code: 'SEARCH_UNAVAILABLE', message: '搜索暂不可用' })
  await assert.rejects(searchVideos('关键词'), /加载失败/)
})

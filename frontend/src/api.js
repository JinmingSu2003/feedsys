import { md5 } from '../../backend/web/assets/md5.js'

export const defaultCoverPath = '/ui-assets/cover.png'

// 普通接口共用的请求入口。默认发送 POST，调用方可传 token 做认证、传 signal 取消请求。
export async function request(path, { body, token, method = 'POST', signal, keepalive = false } = {}) {
  const headers = new Headers({ Accept: 'application/json' })
  if (token) headers.set('Authorization', 'Bearer ' + token)
  // 上传分片用 FormData，浏览器会自动补齐分隔符。其他请求体按 JSON 编码。
  const multipart = body instanceof FormData
  if (body !== undefined && !multipart) headers.set('Content-Type', 'application/json')
  const response = await fetch(path, {
    method,
    headers,
    body: body === undefined || multipart ? body : JSON.stringify(body),
    signal,
    keepalive,
  })
  const data = await response.json().catch(() => null)
  // fetch 收到 401、500 等响应时仍会正常返回，这里统一抛错，调用方可用 error.status 判断。
  if (!response.ok) {
    const message = data?.error || data?.erro || data?.message
    const fallback = response.status === 401 ? '请重新登录。' : '操作失败，请稍后重试。'
    const error = new Error(typeof message === 'string' ? message : fallback)
    error.code = data?.code
    error.status = response.status
    throw error
  }
  return data
}

export async function listComments(videoID, signal) {
  const comments = await request('/comment/getall', { body: { video_id: videoID }, signal })
  if (!Array.isArray(comments)) throw new Error('评论加载失败，请稍后重试。')
  return comments
}

export async function getVideoCommentCount(videoID, signal) {
  const result = await request('/video/comment-count', { body: { id: videoID }, signal })
  const count = result?.comment_counts
  if (!Number.isInteger(count) || count < 0) throw new Error('评论数量加载失败。')
  return count
}

export function publishComment(videoID, content, token, signal, { parentID, returnID } = {}) {
  return request('/comment/publish', {
    body: { video_id: videoID, content, parent_id: parentID, return_id: returnID },
    token,
    signal,
  })
}

export function requestAIReply(parentID, videoID, message, token) {
  return request('/agent/chat', {
    body: { parent_id: parentID, video_id: videoID, message },
    token,
  })
}

export const searchContextSize = 20

export async function askSearchAI({ keyword, videos, sessionID, question, token, signal }) {
  const search = {
    session_id: sessionID,
    keyword: keyword.slice(0, 512),
    videos: videos.slice(0, searchContextSize).map((video) => ({
      title: video.title || '未命名视频',
      author: video.author,
      description: video.description?.startsWith('feed-seed:') ? '' : video.description,
      summary: video.aisummary,
    })),
  }
  const reply = await request('/agent/chat', { body: { message: question, search }, token, signal })
  if (typeof reply?.content !== 'string' || !reply.content.trim()) throw new Error('AI 暂未返回回答，请重试。')
  return reply.content.trim()
}

export function deleteComment(commentID, token, signal) {
  return request('/comment/delete', { body: { comment_id: commentID }, token, signal })
}

export function deleteVideo(id, token) {
  return request('/video/delete', { body: { id }, token })
}

export async function searchVideos(keyword, { cursor, limit = 20, signal } = {}) {
  const params = new URLSearchParams({ keyword: keyword.trim(), limit })
  if (cursor) params.set('cursor', JSON.stringify(cursor))
  const page = await request('/video/search?' + params, { method: 'GET', signal })
  if (!Array.isArray(page?.videos) || typeof page.has_more !== 'boolean') {
    throw new Error('搜索结果加载失败，请重试。')
  }
  const next = page.next_cursor
  // Keep the cursor ID as a string, including IDs larger than Number.MAX_SAFE_INTEGER.
  if (page.has_more && (!Number.isFinite(next?.score) || next.score < 0 ||
      !Number.isSafeInteger(next.create_time) || typeof next.id !== 'string' || !/^[1-9]\d*$/.test(next.id) ||
      (cursor && cursor.score === next.score && cursor.create_time === next.create_time && cursor.id === next.id))) {
    throw new Error('搜索结果翻页失败，请刷新后重试。')
  }
  return { videos: page.videos.map(normalizeVideo), cursor: page.has_more ? next : null }
}

export function addWatchHistory(watches, token, signal, keepalive) {
  return request('/history/add', { body: { watches }, token, signal, keepalive })
}

export async function listWatchHistory(token, signal) {
  const videos = await request('/history/getall?include=videos', { method: 'GET', token, signal })
  if (!Array.isArray(videos)) throw new Error('观看记录加载失败，请重试。')
  return videos.map(normalizeVideo)
}

export async function getProfile({ authorID, token, signal }) {
  const path = authorID ? '/account/profile/' + authorID : '/account/profile'
  const data = await request(path, { method: 'GET', token: authorID ? undefined : token, signal })
  if (!data?.account?.id || (authorID && data.account.id !== authorID) ||
      typeof data.account.username !== 'string' || !Array.isArray(data.videos) ||
      ![data.follower_count, data.following_count, data.video_count, data.total_likes]
        .every((count) => Number.isInteger(count) && count >= 0)) {
    throw new Error('个人资料加载失败。')
  }
  return { ...data, videos: data.videos.map(normalizeVideo) }
}

export async function listFollowedAccountIDs(token, signal) {
  const data = await request('/follow/my-following', { method: 'GET', token, signal })
  if (!Array.isArray(data?.following) || data.following.some((item) => !Number.isSafeInteger(item?.user_id) || item.user_id <= 0)) {
    throw new Error('关注状态加载失败。')
  }
  return new Set(data.following.map((item) => item.user_id))
}

export function setAuthorFollow(authorID, followed, token, signal) {
  return request(followed ? '/follow/follow' : '/follow/unfollow', { token, signal, body: { user_id: authorID } })
}

export async function streamNotifications(token, signal, onNotification, onConnect) {
  const response = await fetch('/notification/stream', {
    headers: { Accept: 'text/event-stream', Authorization: 'Bearer ' + token },
    signal,
  })
  if (response.status === 401 || response.status === 403) return false
  const contentType = response.headers.get('Content-Type')?.split(';')[0].trim()
  if (!response.ok || !response.body || contentType !== 'text/event-stream') {
    await response.body?.cancel()
    throw new Error('通知连接失败。')
  }

  if (!signal.aborted) onConnect?.()
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let data = []
  try {
    while (!signal.aborted) {
      const { value, done } = await reader.read()
      if (done || signal.aborted) break
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split(/\r?\n/)
      buffer = lines.pop()
      for (const line of lines) {
        if (line.startsWith('data:')) {
          data.push(line.slice(5).replace(/^ /, ''))
        } else if (line === '' && data.length) {
          const payload = data.join('\n')
          data = []
          let notification
          try {
            notification = JSON.parse(payload)
          } catch {
            continue
          }
          onNotification(notification)
        }
      }
    }
  } finally {
    reader.releaseLock()
  }
  return true
}

export function mediaURL(value) {
  if (!value || typeof value !== 'string') return ''
  try {
    const url = new URL(value, window.location.origin)
    return ['http:', 'https:'].includes(url.protocol) ? url.href : ''
  } catch {
    return ''
  }
}

// 把不同接口的视频字段统一成组件使用的格式，例如 play_url → playURL、like_counts → count。
export function normalizeVideo(video) {
  const playURL = mediaURL(video.play_url)
  let coverURL = mediaURL(video.cover_url)
  const cover = coverURL && new URL(coverURL)
  if (cover?.origin === window.location.origin && cover.pathname === defaultCoverPath) coverURL = ''
  // Old records can still have the default URL. A custom cover can also go offline.
  const localUpload = playURL.startsWith(window.location.origin + '/static/videos/') &&
    /\/\d+\/\d{8}\/[a-f0-9]{32}\.mp4$/.test(playURL)
  const generatedCoverURL = localUpload ? playURL.replace(/\.mp4$/, '.jpg') : ''
  return {
    ...video,
    authorID: video.author?.id ?? video.author_id,
    author: video.author?.username || video.username || '未知作者',
    count: Math.max(0, Number(video.like_counts ?? video.likes_count) || 0),
    commentCount: Math.max(0, Number(video.comment_counts) || 0),
    playURL,
    coverURL: coverURL || generatedCoverURL,
    generatedCoverURL,
  }
}

export function mediaPath(value) {
  const url = new URL(value)
  return url.origin === window.location.origin ? url.pathname + url.search + url.hash : url.href
}

async function hashVideoFile(file, chunkSize, signal) {
  const subtle = globalThis.crypto?.subtle
  if (subtle) {
    const bytes = await file.arrayBuffer()
    signal?.throwIfAborted?.()
    return new Uint8Array(await subtle.digest('SHA-256', bytes))
  }

  const { sha256 } = await import('@noble/hashes/sha2')
  const hash = sha256.create()
  for (let offset = 0; offset < file.size; offset += chunkSize) {
    signal?.throwIfAborted?.()
    const chunk = await file.slice(offset, offset + chunkSize).arrayBuffer()
    hash.update(new Uint8Array(chunk))
  }
  return hash.digest()
}

export async function uploadVideo(file, token, onProgress, resume, signal) {
  const chunkSize = 2 * 1024 * 1024
  if (!file || !/\.mp4$/i.test(file.name) || file.size < 1 || file.size > 200 * 1024 * 1024) {
    throw new Error('请选择不超过 200 MiB 的 MP4 文件。')
  }
  signal?.throwIfAborted?.()
  const total = Math.ceil(file.size / chunkSize)
  const hash = await hashVideoFile(file, chunkSize, signal)
  signal?.throwIfAborted?.()
  const fileHash = Array.from(hash, (byte) => byte.toString(16).padStart(2, '0')).join('')
  if (resume.hash !== fileHash || !resume.id) {
    const init = await request('/video/init-upload', { token, signal, body: {
      filename: file.name,
      file_size: file.size,
      chunk_size: chunkSize,
      total_chunks: total,
      file_hash: fileHash,
    } })
    if (!init?.upload_id) throw new Error('上传初始化失败，请重试。')
    resume.hash = fileHash
    resume.id = init.upload_id
  }
  const body = { upload_id: resume.id }
  const status = await request('/video/upload-status', { token, body, signal })
  if (status?.total_chunks !== total) throw new Error('上传会话与所选文件不一致。')
  const complete = new Set(status.uploaded_chunks ?? [])
  onProgress(complete.size, total)
  for (let index = 0; index < total; index++) {
    if (complete.has(index)) continue
    const chunk = file.slice(index * chunkSize, (index + 1) * chunkSize)
    const form = new FormData()
    form.append('upload_id', resume.id)
    form.append('chunk_index', String(index))
    form.append('chunk_hash', md5(await chunk.arrayBuffer()))
    form.append('file', chunk, index + '.part')
    await request('/video/upload-chunk', { token, body: form, signal })
    complete.add(index)
    onProgress(complete.size, total)
  }
  const video = await request('/video/complete-upload', { token, body, signal })
  resume.id = ''
  const playURL = mediaURL(video?.play_url ?? video?.url)
  const coverURL = mediaURL(video?.cover_url)
  if (!playURL || !coverURL) throw new Error('服务端未返回播放地址或封面地址。')
  return { playURL, coverURL }
}

import { useCallback, useEffect, useRef, useState } from 'react'
import { normalizeVideo, request } from './api'

const initial = { videos: [], pending: true, error: '', hasMore: false }

export function useVideoFeed({ kind, accountID, activeSession, onSessionExpired, enabled = true, revision = 0 }) {
  // feed 中的列表和加载状态用于渲染。分页游标、已见 ID 等只在请求时用，放在 ref 里跨渲染保存。
  const [feed, setFeed] = useState(initial)
  const requestState = useRef(null)
  const following = kind === 'follow'
  const popular = kind === 'popularity'
  const endpoint = popular ? '/feed/popularity' : following ? '/feed/follow' : '/feed/latest'

  // 换账号或 revision 变化时，React 先执行上次返回的清理函数，取消旧请求，再初始化分页状态。
  useEffect(() => {
    const state = { accountID, revision, controller: null, time: 0, id: 0, offset: 0, ids: new Set(), started: false }
    requestState.current = state
    return () => state.controller?.abort()
  }, [accountID, revision])

  // load(true) 从头加载，load(false) 追加下一页。刚发布的视频可以先放在列表首位。
  const load = useCallback(async (reset = false, published = null) => {
    const account = activeSession.current
    if (account?.account_id !== accountID || (following && !account)) return
    const state = requestState.current
    if (!state || state.accountID !== accountID || state.revision !== revision || (state.controller && !reset)) return
    state.controller?.abort()
    const controller = new AbortController()
    state.controller = controller
    state.started = true
    const isCurrent = () => !controller.signal.aborted && requestState.current === state && activeSession.current?.account_id === accountID
    if (reset) {
      state.offset = 0
      state.time = 0
      state.id = 0
      state.ids.clear()
    }
    const first = published?.id ? [normalizeVideo(published)] : []
    if (first.length) state.ids.add(published.id)
    const cursorTime = state.time
    const cursorID = state.id
    // 最新流按时间翻页，关注流再用 ID 区分同一时间的视频。热门流仅在游客模式下传 offset。
    const body = { limit: 10 }
    if (!popular) body.latest_time = cursorTime
    if (popular && !account) body.offset = state.offset
    if (following) body.latest_id = cursorID
    setFeed((value) => ({ ...(reset ? { ...initial, videos: first } : value), accountID, revision, pending: true, error: '' }))
    try {
      const options = {
        body,
        token: account?.token,
        signal: controller.signal,
      }
      const page = await request(endpoint, options).catch(async (error) => {
        if (!isCurrent() || !account || error.status !== 401) throw error
        await onSessionExpired(account)
        const renewed = activeSession.current
        if (!isCurrent() || !renewed?.token || renewed.token === account.token) throw error
        return request(endpoint, { ...options, token: renewed.token })
      })
      if (!isCurrent()) return
      if (!Array.isArray(page?.video_list)) throw new Error('视频列表加载失败。')
      // 首屏可能再次返回刚发布的视频，后续页面也可能重叠。按 ID 去重后再转换成组件使用的字段。
      const videos = []
      for (const video of page.video_list) {
        if (state.ids.has(video.id)) continue
        state.ids.add(video.id)
        videos.push(normalizeVideo(video))
      }
      let hasMore = !!page.has_more
      if (popular) {
        if (!account) {
          const offset = page.next_offset
          hasMore = hasMore && Number.isSafeInteger(offset) && offset > state.offset
          if (hasMore) state.offset = offset
        }
      } else {
        const nextTime = Number(page.next_time)
        const nextID = Number(page.next_id)
        const advances = !cursorTime || nextTime < cursorTime || (following && nextTime === cursorTime && nextID < cursorID)
        const validCursor = nextTime > 0 && (!following || (Number.isSafeInteger(nextID) && nextID > 0))
        hasMore = !!(hasMore && advances && validCursor && (following || videos.length))
        state.time = nextTime
        state.id = following ? nextID : 0
      }
      // 函数式更新拿到最新的列表，拼出新数组。App 重新渲染时就能读到追加的视频。
      setFeed((value) => ({ ...value, videos: [...value.videos, ...videos], pending: false, error: '', hasMore }))
    } catch (error) {
      if (isCurrent()) setFeed((value) => ({ ...value, pending: false, error: error.message }))
    } finally {
      if (state.controller === controller) state.controller = null
    }
  }, [accountID, activeSession, endpoint, following, onSessionExpired, popular, revision])

  // 首次请求从这里发起。切回已加载的栏目时，started 让它保留原列表。
  useEffect(() => {
    if (enabled && !requestState.current?.started) load(true)
  }, [enabled, load])

  const currentFeed = feed.accountID === accountID && feed.revision === revision ? feed : initial
  return { ...currentFeed, load }
}

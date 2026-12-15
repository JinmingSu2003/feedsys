import { useCallback, useEffect, useRef } from 'react'
import { addWatchHistory } from './api'

const syncInterval = 10 * 60 * 1000
const keepaliveLimit = 500

function readPending(key) {
  try {
    const watches = JSON.parse(sessionStorage.getItem(key) || '[]')
    return new Map(watches.map((watch) => [watch.video_id, watch]))
  } catch {
    return new Map()
  }
}

function savePending({ key, pending }) {
  try {
    if (pending.size) sessionStorage.setItem(key, JSON.stringify([...pending.values()]))
    else sessionStorage.removeItem(key)
  } catch {
    // Keep the queue in memory when storage is unavailable.
  }
}

export function useWatchHistory(accountID, activeSession, onSessionExpired, notify) {
  const currentQueue = useRef(null)

  const getQueue = useCallback((id) => {
    if (currentQueue.current?.accountID !== id) {
      currentQueue.current?.controller.abort()
      const key = `video-feed-pending-history:${id}`
      currentQueue.current = { accountID: id, key, pending: readPending(key), controller: new AbortController(), sending: null }
    }
    return currentQueue.current
  }, [])

  function recordWatch(videoID, id) {
    if (activeSession.current?.account_id !== id) return
    const queue = getQueue(id)
    queue.pending.delete(videoID)
    queue.pending.set(videoID, { video_id: videoID, watch_time: new Date().toISOString() })
    savePending(queue)
  }

  const flushHistory = useCallback(async (closing = false) => {
    const id = activeSession.current?.account_id
    if (!id) return
    const queue = getQueue(id)
    const { signal } = queue.controller
    if (!closing && queue.sending) {
      await queue.sending.promise
      if (queue.sending) return queue.sending.promise
    }
    if (signal.aborted || activeSession.current?.account_id !== id) return

    const account = activeSession.current
    const pending = [...queue.pending.values()]
    const watches = closing
      ? pending.filter((watch) => queue.sending?.keepalive !== true || !queue.sending.watches.has(watch)).slice(-keepaliveLimit)
      : pending
    if (!watches.length) return

    const keepalive = watches.length <= keepaliveLimit
    const send = async () => {
      try {
        await addWatchHistory(watches, account.token, signal, keepalive)
      } catch (error) {
        if (closing || signal.aborted || error.status !== 401) throw error
        await onSessionExpired(account)
        const renewed = activeSession.current
        if (signal.aborted || renewed?.account_id !== id || renewed.token === account.token) throw error
        await addWatchHistory(watches, renewed.token, signal, keepalive)
      }

      for (const watch of watches) {
        if (queue.pending.get(watch.video_id) === watch) queue.pending.delete(watch.video_id)
      }
      savePending(queue)
    }

    const promise = send().catch(() => {
      if (!closing && !signal.aborted) notify('观看记录同步失败')
    }).finally(() => {
      if (queue.sending?.promise === promise) queue.sending = null
    })
    if (!closing) queue.sending = { promise, keepalive, watches: new Set(watches) }
    return promise
  }, [activeSession, getQueue, notify, onSessionExpired])

  useEffect(() => {
    if (currentQueue.current && currentQueue.current.accountID !== accountID) {
      currentQueue.current.controller.abort()
      currentQueue.current = null
    }
    if (!accountID) return
    const timer = window.setInterval(() => flushHistory(), syncInterval)
    const pageHide = () => flushHistory(true)
    window.addEventListener('pagehide', pageHide)
    return () => {
      window.clearInterval(timer)
      window.removeEventListener('pagehide', pageHide)
    }
  }, [accountID, flushHistory])

  return { recordWatch, flushHistory }
}

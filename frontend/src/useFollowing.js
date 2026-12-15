import { useCallback, useEffect, useRef, useState } from 'react'
import { listFollowedAccountIDs, setAuthorFollow } from './api'

export function useFollowing(accountID, activeSession, onSessionExpired) {
  const [list, setList] = useState({ accountID: undefined, ids: null, failed: false })
  const [revision, setRevision] = useState(0)
  const [pendingIDs, setPendingIDs] = useState(() => new Set())
  const requests = useRef(new Map())

  const withSession = useCallback(async (account, signal, send) => {
    try {
      return await send(account.token)
    } catch (error) {
      if (signal.aborted || error.status !== 401) throw error
      await onSessionExpired(account)
      const current = activeSession.current
      if (signal.aborted || !current || current.account_id !== account.account_id || current.token === account.token) throw error
      return send(current.token)
    }
  }, [activeSession, onSessionExpired])

  useEffect(() => {
    const account = activeSession.current
    setList({ accountID, ids: null, failed: false })
    if (!account || account.account_id !== accountID) return
    const controller = new AbortController()
    const { signal } = controller
    const isCurrent = () => !signal.aborted && activeSession.current?.account_id === accountID

    withSession(account, signal, (token) => listFollowedAccountIDs(token, signal)).then((ids) => {
      if (isCurrent()) setList({ accountID, ids, failed: false })
    }).catch(() => {
      if (isCurrent()) setList({ accountID, ids: null, failed: true })
    })
    return () => controller.abort()
  }, [accountID, activeSession, revision, withSession])

  useEffect(() => {
    const activeRequests = requests.current
    setPendingIDs(new Set())
    return () => {
      for (const controller of activeRequests.values()) controller.abort()
      activeRequests.clear()
    }
  }, [accountID])

  function getFollow(authorID) {
    if (!Number.isSafeInteger(authorID) || authorID <= 0 || authorID === accountID) return null
    const current = list.accountID === accountID ? list : null
    return {
      followed: current?.ids?.has(authorID) ?? false,
      retry: current?.failed ?? false,
      pending: !!accountID && ((!current?.ids && !current?.failed) || pendingIDs.has(authorID)),
    }
  }

  async function toggleFollow(authorID) {
    const account = activeSession.current
    const state = getFollow(authorID)
    if (!account || account.account_id !== accountID || !state || state.pending || requests.current.has(authorID)) return
    if (state.retry) {
      setRevision((value) => value + 1)
      return
    }

    const controller = new AbortController()
    const { signal } = controller
    const isCurrent = () => !signal.aborted && activeSession.current?.account_id === accountID
    const followed = !state.followed
    requests.current.set(authorID, controller)
    setPendingIDs((ids) => new Set(ids).add(authorID))
    try {
      await withSession(account, signal, (token) => setAuthorFollow(authorID, followed, token, signal))
      if (!isCurrent()) return
      setList((current) => {
        if (current.accountID !== accountID || !current.ids) return current
        const ids = new Set(current.ids)
        if (followed) ids.add(authorID)
        else ids.delete(authorID)
        return { ...current, ids }
      })
      return followed
    } catch (error) {
      if (isCurrent()) throw error
    } finally {
      if (requests.current.get(authorID) === controller) {
        requests.current.delete(authorID)
        setPendingIDs((ids) => {
          const next = new Set(ids)
          next.delete(authorID)
          return next
        })
      }
    }
  }

  return { getFollow, toggleFollow }
}

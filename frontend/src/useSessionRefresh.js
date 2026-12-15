import { useCallback, useEffect, useRef } from 'react'
import { request } from './api'

const refreshLead = 60_000
const retryDelay = 30_000

function refreshTime(token) {
  try {
    const payload = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const { exp, iat } = JSON.parse(atob(payload))
    if (!Number.isFinite(exp)) return NaN
    const lead = Number.isFinite(iat) && iat < exp ? Math.min(refreshLead, (exp - iat) * 500) : refreshLead
    return exp * 1000 - lead
  } catch {
    return NaN
  }
}

export function useSessionRefresh(session, activeSession, updateSession) {
  const pendingRefresh = useRef(null)
  const loggingOut = useRef(false)

  const refreshSession = useCallback(async (current = activeSession.current) => {
    if (!current?.refresh_token || activeSession.current !== current || loggingOut.current) return
    if (pendingRefresh.current?.session === current) return pendingRefresh.current.promise

    const controller = new AbortController()
    const { signal } = controller
    const promise = request('/account/refresh', { body: { refresh_token: current.refresh_token }, signal })
      .then((result) => {
        if (!result?.token) throw new Error('会话刷新失败。')
        if (!signal.aborted && activeSession.current === current) {
          updateSession({ ...current, ...result, refresh_token: result.refresh_token || current.refresh_token })
        }
      })
      .catch((error) => {
        if (error.status === 401 && !signal.aborted && activeSession.current === current) updateSession(null)
        throw error
      })
      .finally(() => {
        if (pendingRefresh.current?.controller === controller) pendingRefresh.current = null
      })
    pendingRefresh.current = { session: current, controller, promise }
    return promise
  }, [activeSession, updateSession])

  const logout = useCallback(async () => {
    const previous = activeSession.current
    if (!previous || loggingOut.current) return
    loggingOut.current = true
    try {
      const pending = pendingRefresh.current
      if (pending?.session === previous) await pending.promise.catch(() => {})

      const current = activeSession.current
      if (current?.account_id !== previous.account_id || current.refresh_token !== previous.refresh_token) return
      try {
        await request('/account/logout', { token: current.token, method: 'GET' })
      } catch (error) {
        if (error.status !== 401) throw error
      }
      if (activeSession.current === current) updateSession(null)
    } finally {
      loggingOut.current = false
    }
  }, [activeSession, updateSession])

  useEffect(() => {
    if (!session?.refresh_token) return
    let nextAttempt = refreshTime(session.token)
    let timer
    let checking = false
    let disposed = false

    function schedule() {
      window.clearTimeout(timer)
      if (disposed || checking || activeSession.current !== session || !Number.isFinite(nextAttempt)) return
      const delay = Math.min(2_147_483_647, Math.max(0, nextAttempt - Date.now()))
      timer = window.setTimeout(check, delay)
    }

    async function check() {
      if (activeSession.current !== session) return
      if (Date.now() >= nextAttempt) {
        checking = true
        try {
          await refreshSession(session)
        } catch {
          // An invalid refresh token clears the session. Other failures can be retried.
        }
        checking = false
        nextAttempt = Date.now() + retryDelay
      }
      schedule()
    }

    schedule()
    document.addEventListener('visibilitychange', schedule)
    window.addEventListener('pageshow', schedule)
    window.addEventListener('online', schedule)
    return () => {
      disposed = true
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', schedule)
      window.removeEventListener('pageshow', schedule)
      window.removeEventListener('online', schedule)

      const pending = pendingRefresh.current
      if (pending?.session === session) {
        pendingRefresh.current = null
        pending.controller.abort()
      }
    }
  }, [session, activeSession, refreshSession])

  return { refreshSession, logout }
}

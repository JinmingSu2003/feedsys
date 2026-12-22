import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ArrowUp, ChevronDown, ChevronUp, LoaderCircle, MessageSquarePlus, Sparkles } from 'lucide-react'
import { askSearchAI, searchContextSize } from './api'

function newSessionID() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (n) => n.toString(16).padStart(2, '0')).join('')
}

export function SearchChat({ keyword, videos, session, initialDraft, onSignIn, onSessionExpired, hidden, loading }) {
  const [sessionID, setSessionID] = useState(newSessionID)
  const [turns, setTurns] = useState([])
  const [draft, setDraft] = useState(initialDraft)
  const [collapsed, setCollapsed] = useState(false)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const request = useRef(null)
  const log = useRef(null)
  const field = useRef(null)
  const count = Math.min(videos.length, searchContextSize)

  useEffect(() => () => request.current?.abort(), [])
  useLayoutEffect(() => {
    const panel = log.current
    if (!panel) return
    const answer = panel.lastElementChild?.querySelector('.chat-answer')
    // Show the beginning of a long reply instead of jumping past it.
    panel.scrollTop = answer && answer.offsetHeight > panel.clientHeight
      ? panel.scrollHeight - answer.offsetHeight : panel.scrollHeight
  }, [turns, pending, error, collapsed, hidden])

  function reset() {
    request.current?.abort()
    request.current = null
    setSessionID(newSessionID())
    setTurns([])
    setDraft('')
    setError('')
    setPending(false)
    field.current.focus()
  }

  async function send(text, retry = false) {
    if (!session) {
      setDraft(text)
      onSignIn(text)
      return
    }
    const question = text.trim()
    if (!question || request.current || loading) return
    const controller = new AbortController()
    request.current = controller
    const { signal } = controller
    const previous = retry || error ? turns.slice(0, -1) : turns
    setTurns([...previous, { question }])
    setPending(true)
    setError('')
    if (!retry) setDraft('')
    try {
      const answer = await askSearchAI({ keyword, videos, sessionID, question, token: session.token, signal })
      if (!signal.aborted) setTurns([...previous, { question, answer }])
    } catch (err) {
      if (signal.aborted) return
      if (err.status === 401) await onSessionExpired(session)
      if (!signal.aborted) setError(err.status === 401 ? '登录状态已更新，请重试。'
        : err instanceof TypeError ? '网络连接失败，请稍后重试。' : err.message)
    } finally {
      if (request.current === controller) {
        request.current = null
        setPending(false)
      }
    }
  }

  const Toggle = collapsed ? ChevronDown : ChevronUp
  return <section className="search-chat" aria-label="AI 搜索助手" hidden={hidden}>
    <header>
      <span className="chat-mark"><Sparkles size={16} aria-hidden="true" /></span>
      <h2>AI 搜索助手</h2>
      <span className="chat-context">{count ? `参考前 ${count} 条视频` : '围绕搜索词提问'}</span>
      {!!turns.length && !collapsed && <button type="button" onClick={reset} title="新对话" aria-label="新对话">
        <MessageSquarePlus size={17} /><span>新对话</span>
      </button>}
      <button type="button" aria-expanded={!collapsed} aria-label={collapsed ? '展开对话' : '收起对话'}
        onClick={() => setCollapsed(!collapsed)}><Toggle size={18} /></button>
    </header>
    {!collapsed && <>
      <div className="chat-log" role="log" aria-label="对话记录" ref={log}>
        {turns.map(({ question, answer }, index) => <div className="chat-turn" key={index}>
          <p className="chat-question">{question}</p>
          {answer && <p className="chat-answer"><Sparkles size={16} aria-label="AI" />{answer}</p>}
        </div>)}
        {pending && <p className="chat-wait"><LoaderCircle size={16} />正在思考…</p>}
        {error && <div className="chat-error" role="alert">{error}
          <button type="button" onClick={() => send(turns.at(-1).question, true)}>重试</button>
        </div>}
      </div>
      <form onSubmit={(event) => { event.preventDefault(); send(draft) }}>
        <textarea ref={field} rows={1} maxLength={2000} value={draft} aria-label="向 AI 提问"
          placeholder={turns.length ? '继续追问…' : '想了解什么？问问 AI'}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || event.keyCode === 229) return
            event.preventDefault()
            send(draft)
          }} />
        <button type="submit" className="chat-send" disabled={pending || loading || (!!session && !draft.trim())}
          aria-label={session ? '发送问题' : '登录后提问'}>
          {session ? <ArrowUp size={19} strokeWidth={2.5} /> : '登录提问'}
        </button>
      </form>
      {!turns.length && count > 0 && <div className="chat-prompts">
        <button type="button" onClick={() => send('帮我选一条值得先看的视频，说明理由。')}>帮我选一条</button>
        {count > 1 && <button type="button" onClick={() => send(`对比前 ${Math.min(count, 3)} 条视频，它们有什么区别？`)}>
          对比前 {Math.min(count, 3)} 条视频
        </button>}
      </div>}
    </>}
  </section>
}

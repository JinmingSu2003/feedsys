import { useCallback, useEffect, useRef, useState } from 'react'
import { MessageCircle, RefreshCw, Send, Trash2, X } from 'lucide-react'
import { AuthorLink } from './AuthorLink'
import { deleteComment, getVideoCommentCount, listComments, publishComment, requestAIReply } from './api'

const commentTime = new Intl.DateTimeFormat('zh-CN', {
  month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit',
})

function groupComments(items) {
  const threads = new Map()
  for (const item of items) {
    const rootID = item.parent_id ? item.top_parent_id || item.parent_id : item.id
    if (!threads.has(rootID)) threads.set(rootID, { rootID, root: null, replies: [] })
    const thread = threads.get(rootID)
    if (item.parent_id) thread.replies.push(item)
    else thread.root = item
  }
  return Array.from(threads.values()).reverse()
}

export function Comments({ video, commentCount, session, onAuthor, onSignIn, onSessionExpired, onClose, onCountChange }) {
  const [list, setList] = useState({ items: [], pending: true, error: '' })
  const [draft, setDraft] = useState('')
  const [replyTarget, setReplyTarget] = useState(null)
  const [confirmID, setConfirmID] = useState(null)
  const [busy, setBusy] = useState('')
  const [feedback, setFeedback] = useState(null)
  const field = useRef(null)
  const request = useRef(null)
  const nextLocalID = useRef(0)

  const refreshCount = useCallback(async (signal) => {
    try {
      const count = await getVideoCommentCount(video.id, signal)
      if (!signal.aborted) onCountChange(video.id, count)
      return count
    } catch {
      // Keep the last video count when it cannot be refreshed.
    }
  }, [video.id, onCountChange])

  const load = useCallback(async () => {
    if (request.current) return
    const controller = new AbortController()
    const { signal } = controller
    request.current = controller
    setList((value) => ({ ...value, pending: true, error: '' }))
    setFeedback(null)

    try {
      const [items] = await Promise.all([listComments(video.id, signal), refreshCount(signal)])
      if (!signal.aborted) setList({ items, pending: false, error: '' })
    } catch {
      if (!signal.aborted) {
        setList((value) => ({ ...value, pending: false, error: '评论加载失败，请重试。' }))
      }
    } finally {
      if (request.current === controller) request.current = null
    }
  }, [video.id, refreshCount])

  useEffect(() => {
    load()
    return () => {
      request.current?.abort()
      request.current = null
    }
  }, [load])

  async function write({ operation, send, onSuccess, queued }) {
    if (request.current || !session) return
    const controller = new AbortController()
    const { signal } = controller
    request.current = controller
    setBusy(operation)
    setConfirmID(null)
    setFeedback(null)

    try {
      const result = await send(signal)
      if (signal.aborted) return
      onSuccess(result)
      setFeedback({ message: `评论已${operation}` })
      // A queued write can return before the database count changes.
      for (const delay of queued ? [0, 200, 400, 800] : [0]) {
        if (delay) await new Promise((resolve) => window.setTimeout(resolve, delay))
        if (signal.aborted) break
        const count = await refreshCount(signal)
        if (count === undefined || count !== commentCount) break
      }
    } catch (error) {
      if (signal.aborted) return
      if (error.status === 401) await onSessionExpired(session)
      if (!signal.aborted) setFeedback({ error: true, message: `${operation}评论失败，请重试。` })
    } finally {
      if (request.current === controller) request.current = null
      if (!signal.aborted) setBusy('')
    }
  }

  function submit(event) {
    event.preventDefault()
    const content = draft.trim()
    if (!content || !session || list.error) return
    if (new TextEncoder().encode(content).length > 65535) {
      setFeedback({ error: true, message: '评论内容过长，请缩短后再发送。' })
      return
    }

    const parentID = replyTarget?.id
    const mentionsAI = content.includes('@ai')
    write({
      operation: '发布',
      queued: !mentionsAI,
      send: (signal) => publishComment(video.id, content, session.token, signal, {
        parentID, returnID: mentionsAI || undefined,
      }),
      onSuccess: (result) => {
        const posted = {
          id: result?.comment_id || `local-${++nextLocalID.current}`,
          parent_id: parentID,
          top_parent_id: replyTarget?.top_parent_id || parentID,
          author_id: session.account_id,
          username: session.username,
          content,
          created_at: new Date().toISOString(),
        }
        setList((value) => ({ ...value, items: [...value.items, posted].slice(-200) }))
        setDraft((value) => value === draft ? '' : value)
        setReplyTarget((value) => value?.id === parentID ? null : value)
        if (mentionsAI && result?.comment_id) {
          const message = content.replaceAll('@ai', '').trim() || content
          requestAIReply(result.comment_id, video.id, message, session.token).catch((error) => {
            if (error.status === 401) return onSessionExpired(session)
            console.warn('无法触发 AI 回复', error)
          })
        }
      },
    })
  }

  function startReply(comment) {
    if (!session) {
      onSignIn()
      return
    }
    setReplyTarget(comment)
    setConfirmID(null)
    field.current?.focus()
  }

  function remove(comment) {
    if (comment.author_id !== session?.account_id) return
    const removes = (item) => item.id === comment.id
      || (!comment.parent_id && item.top_parent_id === comment.id)
    write({
      operation: '删除',
      queued: true,
      send: (signal) => deleteComment(comment.id, session.token, signal),
      onSuccess: () => {
        setList((value) => ({ ...value, items: value.items.filter((item) => !removes(item)) }))
        setReplyTarget((value) => value && removes(value) ? null : value)
      },
    })
  }

  const commentsByID = new Map(list.items.map((comment) => [comment.id, comment]))
  const threads = groupComments(list.items)

  function renderComment(comment, rootID) {
    const username = comment.username || '用户'
    const date = new Date(comment.created_at)
    const nestedReply = comment.parent_id && comment.parent_id !== rootID
    const parent = nestedReply ? commentsByID.get(comment.parent_id) : null
    const hasServerID = typeof comment.id === 'number'
    return <div className="comment-item">
      <span className="comment-avatar" aria-hidden="true">{Array.from(username)[0]}</span>
      <div className="comment-text">
        <h3>{comment.parent_id && username === 'AI' ? 'AI 回复'
          : <AuthorLink id={comment.author_id} name={username} onAuthor={onAuthor}>{username}</AuthorLink>}</h3>
        {!!nestedReply && <span className="comment-meta">
          {parent ? `回复 @${parent.username || '用户'}` : '回复的评论暂不可见'}
        </span>}
        <p>{comment.content}</p>
        <div className="comment-actions">
          {!Number.isNaN(date.getTime()) && <time className="comment-meta" dateTime={comment.created_at}>
            {commentTime.format(date)}
          </time>}
          <button className="text-button" type="button" onClick={() => startReply(comment)} disabled={!!busy || !hasServerID}
            aria-label={`回复 ${username}`}>回复</button>
        </div>
      </div>
      {comment.author_id === session?.account_id && (confirmID === comment.id
        ? <div className="comment-confirm">
          <button className="text-button" type="button" onClick={() => remove(comment)} disabled={!!busy}>确认删除</button>
          <button className="text-button" type="button" onClick={() => setConfirmID(null)}>取消</button>
        </div>
        : <button className="icon-button comment-delete" type="button" aria-label="删除评论"
          onClick={() => setConfirmID(comment.id)} disabled={!!busy || !hasServerID}>
          <Trash2 size={16} />
        </button>)}
    </div>
  }

  return <section className="comments-panel" aria-labelledby="comments-title">
    <header className="comments-header">
      <div className="comments-heading">
        <h2 id="comments-title">评论</h2>
        <span className="comments-count">{commentCount} 条</span>
      </div>
      <button className="icon-button comments-refresh" type="button" aria-label="刷新评论" title="刷新评论"
        disabled={list.pending || !!busy} onClick={load}><RefreshCw size={18} /></button>
      <button className="icon-button" type="button" aria-label="关闭评论" onClick={onClose}><X size={21} /></button>
    </header>

    <div className="comments-content" aria-busy={list.pending}>
      {list.error ? <div className="comments-state">
        <p role="alert">{list.error}</p>
        <button className="text-button" type="button" onClick={load}>重试</button>
      </div> : !threads.length && <div className="comments-state" role="status">
        {!list.pending && <MessageCircle size={30} strokeWidth={1.45} aria-hidden="true" />}
        <p>{list.pending ? '正在加载评论…' : '还没有评论'}</p>
      </div>}
      {!!threads.length && <ul className="comments-list">
        {threads.map(({ rootID, root, replies }) => <li className="comment-thread" key={rootID}>
          {root ? renderComment(root, rootID) : <p className="comment-missing">顶级评论暂不可见</p>}
          {!!replies.length && <ul className="comment-replies">
            {replies.map((reply) => <li key={reply.id}>{renderComment(reply, rootID)}</li>)}
          </ul>}
        </li>)}
      </ul>}
    </div>

    <div className="comment-composer">
      {feedback && <div className="comment-feedback">
        <p role={feedback.error ? 'alert' : 'status'}>{feedback.message}</p>
      </div>}
      {session && replyTarget && <div className="comment-reply-target">
        <span>回复 @{replyTarget.username || '用户'}</span>
        <button className="text-button" type="button" onClick={() => setReplyTarget(null)} disabled={!!busy}>取消回复</button>
      </div>}
      {session ? <form className="comment-controls" onSubmit={submit}>
        <textarea ref={field} className="comment-field" aria-label="评论内容"
          placeholder={replyTarget ? '写下你的回复…' : '说点什么…'} rows={1}
          value={draft} onChange={(event) => setDraft(event.target.value)} />
        <button className="primary comment-submit" type="submit" aria-label="发送评论" title="发送评论"
          disabled={!draft.trim() || list.pending || !!list.error || !!busy} aria-busy={busy === '发布'}>
          <Send size={18} />
        </button>
      </form> : <button className="primary comment-signin" type="button" onClick={onSignIn}>登录后评论</button>}
    </div>
  </section>
}

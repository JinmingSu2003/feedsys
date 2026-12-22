import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { FileVideo, Heart, Link2, LogOut, Monitor, Moon, RefreshCw, Share2, Sun, Trash2, UploadCloud, X } from 'lucide-react'
import { AuthorLink } from './AuthorLink'
import { defaultCoverPath, mediaPath, mediaURL, request, uploadVideo } from './api'
import { VideoCover } from './VideoCover'

function Dialog({ title, close, busy, className, style, children }) {
  const dialog = useRef(null)
  useLayoutEffect(() => {
    const element = dialog.current
    element.showModal()
    return () => element.close()
  }, [])
  return <dialog ref={dialog} className={className} style={style} aria-labelledby="dialog-title"
    onCancel={(event) => {
      event.preventDefault()
      if (!busy) close()
    }}
    onClick={(event) => { if (!busy && event.target === event.currentTarget) close() }}>
    <section className="dialog-body">
      <header className="dialog-heading">
        <h2 id="dialog-title">{title}</h2>
        <button className="icon-button" aria-label="关闭" onClick={close} disabled={busy}><X size={22} /></button>
      </header>
      {children}
    </section>
  </dialog>
}

export function ShareDialog({ video, anchor, canDelete, onAuthor, onShare, onDelete, close }) {
  const [confirming, setConfirming] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [error, setError] = useState('')
  const [position, setPosition] = useState()
  const cancel = useRef(null)

  useLayoutEffect(() => {
    function positionPanel() {
      const { left, bottom } = anchor.getBoundingClientRect()
      setPosition({
        '--share-right': `${Math.max(12, window.innerWidth - left + 12)}px`,
        '--share-bottom': `${Math.max(12, window.innerHeight - bottom)}px`,
      })
    }
    positionPanel()
    window.addEventListener('resize', positionPanel)
    return () => window.removeEventListener('resize', positionPanel)
  }, [anchor])

  useEffect(() => {
    if (confirming) cancel.current?.focus()
  }, [confirming])

  async function confirmDelete() {
    if (deleting) return
    setDeleting(true)
    setError('')
    try {
      await onDelete(video)
    } catch (err) {
      setError(err.message)
    } finally {
      setDeleting(false)
    }
  }

  return <Dialog title="分享视频" close={close} busy={deleting} className="share-panel" style={position}>
    <div className="share-content">
      <div className="share-preview">
        <VideoCover className="share-cover" video={video} fallback={<FileVideo size={22} />} />
        <div className="share-preview-copy">
          <strong>{video.title || '未命名视频'}</strong>
          <span><AuthorLink id={deleting ? null : video.authorID} name={video.author} onAuthor={onAuthor}>
            @{video.author}
          </AuthorLink></span>
        </div>
      </div>
      {confirming && canDelete && <p className="share-confirmation">确定删除这条视频？</p>}
      {error && <p className="form-error" role="alert">{error}</p>}
    </div>
    <footer className="share-actions">
      {confirming && canDelete ? <>
        <button ref={cancel} className="secondary" type="button" disabled={deleting} onClick={() => {
          setConfirming(false)
          setError('')
        }}>取消</button>
        <button className="secondary video-delete" type="button" disabled={deleting} onClick={confirmDelete}>
          {deleting ? '正在删除…' : '确认删除'}
        </button>
      </> : <>
        {video.playURL && <button className="primary share-copy" type="button" onClick={() => {
          close()
          onShare(video, { copy: true })
        }}><Link2 size={17} />复制链接</button>}
        {video.playURL && navigator.share && <button className="icon-button" type="button"
          aria-label="系统分享" title="系统分享" onClick={() => {
            close()
            onShare(video)
          }}><Share2 size={18} /></button>}
        {canDelete && <button className="secondary video-delete" type="button" onClick={() => setConfirming(true)}>
          <Trash2 size={17} />删除视频
        </button>}
      </>}
    </footer>
  </Dialog>
}

const appearanceOptions = [
  { value: 'dark', label: '深色', icon: Moon },
  { value: 'light', label: '浅色', icon: Sun },
  { value: 'system', label: '跟随系统', icon: Monitor },
]

export function AppearanceDialog({ value, onChange, close }) {
  return <Dialog title="外观" close={close}>
    <fieldset className="appearance-options" aria-label="主题">
      {appearanceOptions.map(({ value: option, label, icon: Icon }) => <label className="appearance-option" key={option}>
        <Icon size={19} aria-hidden="true" />
        <span>{label}</span>
        <input type="radio" name="appearance" value={option} checked={value === option} onChange={() => onChange(option)} />
      </label>)}
    </fieldset>
  </Dialog>
}

export function AccountDialog({ session, onSession, onRefresh, onLogout, close }) {
  const [mode, setMode] = useState('login')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const create = mode === 'create'

  async function authenticate(event) {
    event.preventDefault()
    if (busy) return
    const fields = new FormData(event.currentTarget)
    const body = { username: fields.get('username').trim(), password: fields.get('password') }
    setBusy(true)
    setError('')
    try {
      if (!body.username) throw new Error('请输入用户名。')
      if (create) await request('/account/create', { body })
      const data = await request('/account/login', { body })
      if (!data?.token || !data.account_id) throw new Error('登录响应不完整。')
      onSession(data)
      close()
    } catch (error) {
      setError(error.message)
    } finally {
      setBusy(false)
    }
  }

  async function manage(action) {
    setBusy(true)
    setError('')
    try {
      if (action === 'logout') await onLogout()
      else await onRefresh()
      close()
    } catch (error) {
      setError(error.message)
    } finally {
      setBusy(false)
    }
  }

  return <Dialog title={session ? '我的账号' : create ? '注册账号' : '登录影流'} close={close}>
    {session ? <>
      <div className="account-profile"><span className="avatar">{Array.from(session.username || '用')[0]}</span>
        <strong>{session.username}</strong></div>
      <div className="form-buttons">
        <button className="secondary" disabled={busy || !session.refresh_token} onClick={() => manage('refresh')}><RefreshCw size={16} />续期登录</button>
        <button className="secondary" disabled={busy} onClick={() => manage('logout')}><LogOut size={16} />退出登录</button>
      </div>
    </> : <form className="dialog-form" onSubmit={authenticate}>
      <label>用户名<input name="username" autoComplete="username" maxLength="255" required /></label>
      <label>密码<input name="password" type="password" autoComplete={create ? 'new-password' : 'current-password'} required /></label>
      <button className="primary wide" disabled={busy} type="submit">{busy ? '处理中…' : create ? '注册并登录' : '登录'}</button>
      <button className="text-button" disabled={busy} type="button" onClick={() => {
        setError('')
        setMode(create ? 'login' : 'create')
      }}>{create ? '已有账号，返回登录' : '还没有账号？注册'}</button>
    </form>}
    {error && <p className="form-error" role="alert">{error}</p>}
  </Dialog>
}

const notificationTime = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })

export function NotificationDialog({ token, revision, unread, refresh, close }) {
  const [list, setList] = useState({ items: [], pending: true, error: '' })
  const [marking, setMarking] = useState(null)
  const [markError, setMarkError] = useState('')
  const markRequest = useRef(null)

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    setList((value) => ({ ...value, pending: true, error: '' }))
    request('/notification/list', { token, signal }).then((result) => {
      if (signal.aborted) return
      if (!Array.isArray(result?.notifications)) throw new Error('通知加载失败。')
      setList({ items: result.notifications, pending: false, error: '' })
    }).catch((error) => {
      if (!signal.aborted) setList((value) => ({ ...value, pending: false, error: error.message }))
    })
    return () => controller.abort()
  }, [token, revision])

  useEffect(() => () => markRequest.current?.abort(), [])

  async function markRead(id) {
    if (markRequest.current) return
    const controller = new AbortController()
    markRequest.current = controller
    setMarking(id ?? 'all')
    setMarkError('')
    try {
      await request('/notification/markRead', { token, signal: controller.signal, body: id == null ? {} : { id } })
      if (!controller.signal.aborted) refresh()
    } catch (error) {
      if (!controller.signal.aborted) setMarkError(error.message)
    } finally {
      markRequest.current = null
      if (!controller.signal.aborted) setMarking(null)
    }
  }

  const hasUnread = unread > 0 || list.items.some((notification) => !notification.is_read)
  return <Dialog title="通知" close={close}>
    {hasUnread && <div className="notification-actions">
      <button className="text-button" disabled={marking !== null} onClick={() => markRead()}>
        {marking === 'all' ? '处理中…' : '全部标为已读'}
      </button>
    </div>}
    {list.error && <div className="notification-error">
      <p className="form-error" role="alert">{list.error}</p>
      <button className="text-button" onClick={refresh}>重试</button>
    </div>}
    {markError && <p className="form-error" role="alert">{markError}</p>}
    {!list.items.length && !list.error && <p className="notification-empty" role="status">
      {list.pending ? '正在加载通知…' : '暂无通知'}
    </p>}
    {!!list.items.length && <ul className="notification-list" aria-busy={list.pending}>
      {list.items.map((notification) => <li key={notification.id} className={notification.is_read ? '' : 'unread'}>
        <span className="notification-icon"><Heart size={17} aria-hidden="true" /></span>
        <div className="notification-copy">
          <p>{notification.type === 'like' ? `有人${notification.content}` : notification.content}</p>
          <time dateTime={notification.created_at}>{notificationTime.format(new Date(notification.created_at))}</time>
        </div>
        {!notification.is_read && <button className="text-button notification-read" disabled={marking !== null}
          aria-label="将这条通知标为已读" onClick={() => markRead(notification.id)}>
          {marking === notification.id ? '处理中…' : '标为已读'}
        </button>}
      </li>)}
    </ul>}
  </Dialog>
}

export function PublishDialog({ session, close, onPublished }) {
  const upload = useRef({})
  const controller = useRef(null)
  const [busy, setBusy] = useState('')
  const [progress, setProgress] = useState(null)
  const [title, setTitle] = useState('')
  const [playURL, setPlayURL] = useState('')
  const [uploaded, setUploaded] = useState(null)
  const [error, setError] = useState('')
  const generatedCover = uploaded?.playURL === mediaURL(playURL.trim()) ? uploaded.coverURL : ''
  const uploadLabel = progress && progress[0] === progress[1] ? '正在生成封面…' : '正在上传视频…'

  useEffect(() => () => controller.current?.abort(), [])

  async function selectFile(event) {
    const file = event.currentTarget.files[0]
    event.currentTarget.value = ''
    if (!file || controller.current) return
    setError('')
    setProgress(null)
    setBusy('upload')
    const task = new AbortController()
    controller.current = task
    try {
      const media = await uploadVideo(file, session.token, (done, total) => setProgress([done, total]), upload.current, task.signal)
      setUploaded(media)
      setPlayURL(media.playURL)
      setTitle((value) => value || file.name.replace(/\.mp4$/i, '').slice(0, 255))
    } catch (error) {
      if (error.status === 404) upload.current = {}
      if (!task.signal.aborted) setError(error.message)
    } finally {
      controller.current = null
      setBusy('')
    }
  }

  async function publish(event) {
    event.preventDefault()
    if (controller.current) return
    setError('')
    const fields = new FormData(event.currentTarget)
    const url = mediaURL(playURL.trim())
    const cover = fields.get('cover_url').trim() || generatedCover
    if (!title.trim() || !url || (cover && !mediaURL(cover))) {
      setError(!title.trim() ? '请输入视频标题。' : !url ? '请选择视频文件或填写有效的视频链接。' : '请输入有效的封面链接。')
      return
    }
    const task = new AbortController()
    controller.current = task
    setBusy('publish')
    try {
      const result = await request('/video/publish', {
        token: session.token,
        signal: task.signal,
        body: {
          title: title.trim(),
          play_url: mediaPath(url),
          description: fields.get('description').trim(),
          cover_url: cover ? mediaPath(mediaURL(cover)) : defaultCoverPath,
        },
      })
      onPublished(result)
    } catch (error) {
      if (!task.signal.aborted) setError(error.message)
    } finally {
      controller.current = null
      setBusy('')
    }
  }

  return <Dialog title="发布视频" close={close}>
    <label className={'upload-zone ' + (busy ? 'upload-busy' : '')}>
      {playURL ? <FileVideo size={25} /> : <UploadCloud size={30} />}
      <strong>{busy === 'upload' ? uploadLabel : playURL ? '更换视频文件' : '选择视频文件'}</strong>
      <span>{progress && busy === 'upload' ? Math.round(progress[0] * 100 / progress[1]) + '%' : 'MP4 · 最大 200 MiB'}</span>
      <input aria-label="选择 MP4 文件" type="file" accept=".mp4,video/mp4" onChange={selectFile} disabled={!!busy} />
    </label>
    {progress && busy === 'upload' && <progress className="upload-progress" aria-label="视频上传进度" value={progress[0]} max={progress[1]} />}
    {mediaURL(playURL) && <video className="upload-preview" src={mediaURL(playURL)} poster={generatedCover || undefined}
      controls playsInline preload={generatedCover ? 'none' : 'metadata'} />}
    <form className="dialog-form" onSubmit={publish}>
      <label>标题<input value={title} onChange={(event) => setTitle(event.target.value)} maxLength="255" required /></label>
      <label>简介 <span>选填</span><textarea name="description" rows="2" maxLength="255" /></label>
      <details className="publish-options">
        <summary>视频及封面链接</summary>
        <label>视频链接<input value={playURL} onChange={(event) => setPlayURL(event.target.value)} placeholder="已上传文件可留空" /></label>
        <label>封面链接 <span>选填</span><input name="cover_url" maxLength="255" placeholder="留空使用视频中间帧" /></label>
      </details>
      <button className="primary wide" disabled={!!busy} type="submit">{busy === 'publish' ? '正在发布…' : '发布视频'}</button>
    </form>
    {error && <p className="form-error" role="alert">{error}</p>}
  </Dialog>
}

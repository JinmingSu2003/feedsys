import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowLeft, Bell, Clapperboard, Compass, Flame, Heart, History, LogIn, Play, Plus, RefreshCw, SunMoon, UserRound, UsersRound, WifiOff,
} from 'lucide-react'
import { deleteVideo, normalizeVideo, request, streamNotifications } from './api'
import { Comments } from './Comments'
import { AccountDialog, AppearanceDialog, NotificationDialog, PublishDialog, ShareDialog } from './Dialogs'
import { EmptyFeed, Feed } from './Feed'
import { WatchHistory } from './History'
import { Profile } from './Profile'
import { SearchBar } from './SearchBar'
import { SearchResults } from './SearchResults'
import { useFollowing } from './useFollowing'
import { useSessionRefresh } from './useSessionRefresh'
import { useVideoFeed } from './useVideoFeed'
import { useWatchHistory } from './useWatchHistory'

const storageKey = 'video-feed-test-session'
const appearanceKey = 'video-feed-appearance'

function queryFromURL() {
  return new URLSearchParams(window.location.search).get('q')?.trim() || ''
}

function authorFromURL() {
  const id = Number(new URLSearchParams(window.location.search).get('author'))
  return Number.isSafeInteger(id) && id > 0 ? { id, videoID: window.history.state?.authorVideoID } : null
}

function savedSession() {
  try {
    const stored = JSON.parse(sessionStorage.getItem(storageKey))
    return stored?.token && stored.account_id ? stored : null
  } catch {
    return null
  }
}

export default function App() {
  // section 决定主页面。点导航时 changeSection 调用 setSection，React 会用新值重新渲染。
  // 首次打开时还要读网址，?q=... 进入搜索，?author=... 在主页面上方显示作者主页。
  const [author, setAuthor] = useState(authorFromURL)
  const [keyword, setKeyword] = useState(queryFromURL)
  const [section, setSection] = useState(keyword ? 'search' : 'latest')
  const [searchRevision, setSearchRevision] = useState(0)
  const [session, setSession] = useState(savedSession)
  const [appearance, setAppearance] = useState(() => document.documentElement.dataset.theme || 'dark')
  const [dialog, setDialog] = useState('')
  const [shareVideo, setShareVideo] = useState(null)
  const [deletedVideoIDs, setDeletedVideoIDs] = useState(() => new Set())
  const [commentVideo, setCommentVideo] = useState(null)
  const [feedVersion, setFeedVersion] = useState(0)
  const [followRevision, setFollowRevision] = useState(0)
  const [audio, setAudio] = useState({ volume: 100, muted: true })
  const [notice, setNotice] = useState('')
  const [unreadNotifications, setUnreadNotifications] = useState(0)
  const [notificationRevision, setNotificationRevision] = useState(0)
  const [favorites, setFavorites] = useState({ videos: [], pending: false, error: '' })
  const [historyRevision, setHistoryRevision] = useState(0)
  const [profileRevision, setProfileRevision] = useState(0)
  const [previewVideo, setPreviewVideo] = useState(null)
  const [changes, setChanges] = useState({})
  const [commentCounts, setCommentCounts] = useState({})
  // 渲染用 session，异步回调用 activeSession.current 检查请求期间是否换了账号。
  // 修改 ref 的 current 不会触发渲染，所以 updateSession 会同时更新两者。
  const activeSession = useRef(session)
  const requests = useRef(new Map())
  const feedbackTimer = useRef(0)
  const commentTrigger = useRef(null)
  const shareTrigger = useRef(null)

  function changeVolume(volume) {
    setAudio((current) => volume > 0 ? { volume, muted: false } : { ...current, muted: true })
  }

  useEffect(() => {
    const root = document.documentElement
    const themeColor = document.querySelector('meta[name="theme-color"]')
    root.dataset.theme = appearance

    function syncThemeColor() {
      themeColor.content = getComputedStyle(root).getPropertyValue('--base').trim()
    }

    syncThemeColor()
    if (appearance !== 'system') return
    const system = window.matchMedia('(prefers-color-scheme: light)')
    system.addEventListener('change', syncThemeColor)
    return () => system.removeEventListener('change', syncThemeColor)
  }, [appearance])

  function updateAppearance(value) {
    setAppearance(value)
    try {
      localStorage.setItem(appearanceKey, value)
    } catch {
      // The preference still applies to the current page when storage is unavailable.
    }
  }

  const notify = useCallback((message) => {
    setNotice(message)
    clearTimeout(feedbackTimer.current)
    feedbackTimer.current = window.setTimeout(() => setNotice(''), 3500)
  }, [])

  const refreshNotifications = useCallback(() => {
    setNotificationRevision((revision) => revision + 1)
  }, [])

  const updateSession = useCallback((next) => {
    const previous = activeSession.current
    activeSession.current = next
    if (previous?.account_id !== next?.account_id) {
      for (const pending of requests.current.values()) pending.abort()
      requests.current.clear()
      setShareVideo(null)
      if (!next || previous) {
        setPreviewVideo(null)
        setCommentVideo(null)
      }
      setChanges({})
      setFavorites({ videos: [], pending: !!next, error: '' })
      setUnreadNotifications(0)
      clearTimeout(feedbackTimer.current)
      setNotice('')
    }
    setSession(next)
    try {
      if (next) sessionStorage.setItem(storageKey, JSON.stringify(next))
      else sessionStorage.removeItem(storageKey)
    } catch {
      // Session state is still available until the page reloads.
    }
  }, [])

  const { refreshSession, logout } = useSessionRefresh(session, activeSession, updateSession)

  const handleSessionExpired = useCallback(async (account) => {
    if (activeSession.current !== account) return
    if (account.refresh_token) {
      try {
        await refreshSession(account)
      } catch {
        // The refresh flow clears invalid sessions and retries temporary failures.
      }
    } else {
      updateSession(null)
    }
    if (!activeSession.current) setDialog('account')
  }, [refreshSession, updateSession])

  // 同一个自定义 Hook 调用三次，各自保存列表和分页位置。最新流默认加载，热门和关注按需加载。
  const feedSession = { accountID: session?.account_id, activeSession, onSessionExpired: handleSessionExpired }
  const latest = useVideoFeed({ ...feedSession, kind: 'latest' })
  const popularVideos = useVideoFeed({ ...feedSession, kind: 'popularity', enabled: section === 'popularity' })
  const followingVideos = useVideoFeed({ ...feedSession, kind: 'follow', enabled: section === 'follow', revision: followRevision })
  const { getFollow, toggleFollow } = useFollowing(session?.account_id, activeSession, handleSessionExpired)
  const { recordWatch, flushHistory } = useWatchHistory(session?.account_id, activeSession, handleSessionExpired, notify)

  async function loadFavorites(signal) {
    const account = activeSession.current
    if (!account) return
    setFavorites((value) => ({ ...value, pending: true, error: '' }))
    try {
      const result = await request('/video/list-my-like', { token: account.token, signal })
      if (!Array.isArray(result)) throw new Error('点赞列表加载失败。')
      if (!signal?.aborted && activeSession.current === account) {
        setFavorites({ videos: result.map(normalizeVideo), pending: false, error: '' })
      }
    } catch (error) {
      if (!signal?.aborted && activeSession.current === account) {
        setFavorites((value) => ({ ...value, pending: false, error: error.message }))
      }
    }
  }

  useEffect(() => {
    const controller = new AbortController()
    if (session) loadFavorites(controller.signal)
    return () => controller.abort()
  }, [session])

  useEffect(() => {
    if (!session) return
    const controller = new AbortController()
    request('/notification/unreadCount', { token: session.token, signal: controller.signal }).then((result) => {
      if (!controller.signal.aborted && activeSession.current === session && Number.isInteger(result?.count)) {
        setUnreadNotifications(result.count)
      }
    }).catch(() => {
      // Opening the notification list or reconnecting will retry the count.
    })
    return () => controller.abort()
  }, [session, notificationRevision])

  useEffect(() => {
    if (!session) return
    const controller = new AbortController()
    const { signal } = controller
    let retry

    async function subscribe() {
      try {
        const reconnect = await streamNotifications(session.token, signal, (notification) => {
          if (activeSession.current !== session || !notification) return
          refreshNotifications()
          if (!notification.content) return
          if (notification.type === 'like') notify(notification.content)
          if (notification.type === 'comment') notify(`新评论：${notification.content}`)
        }, refreshNotifications)
        if (!reconnect) return
      } catch {
        // A network error is retried while this account is still active.
      }
      if (!signal.aborted) retry = window.setTimeout(subscribe, 3000)
    }

    subscribe()
    return () => {
      controller.abort()
      window.clearTimeout(retry)
    }
  }, [session, notify, refreshNotifications])

  useEffect(() => () => clearTimeout(feedbackTimer.current), [])

  // 多个页面可能展示同一条视频。优先使用按视频 ID 保存的点赞变更，未操作过的再查点赞列表。
  const favoriteIDs = new Set(favorites.videos.map((video) => video.id))
  function getLike(video) {
    return changes[video.id] || { liked: favoriteIDs.has(video.id), count: video.count, pending: false }
  }
  function getComments(video) {
    return { commentCount: commentCounts[video.id] ?? video.commentCount ?? 0 }
  }
  const syncCommentCount = useCallback((videoID, count) => {
    setCommentCounts((value) => value[videoID] === count ? value : { ...value, [videoID]: count })
  }, [])

  async function followAuthor(authorID) {
    if (!activeSession.current) {
      setDialog('account')
      return
    }
    try {
      const followed = await toggleFollow(authorID)
      if (typeof followed === 'boolean') {
        refreshProfile()
        setFollowRevision((revision) => revision + 1)
      }
    } catch (error) {
      notify(error.status === 401 ? '登录已过期，请重试。' : error.message)
    }
  }

  function like(video, next) {
    const account = activeSession.current
    if (!account) {
      setDialog('account')
      return false
    }
    const previous = getLike(video)
    if (previous.liked === next) return next
    if (requests.current.has(video.id) || favorites.pending) return false
    const controller = new AbortController()
    requests.current.set(video.id, controller)
    // 这里用乐观更新，先改变爱心和计数，pending 期间禁用按钮。请求失败时用 previous 回滚。
    const updated = { liked: next, count: Math.max(0, previous.count + (next ? 1 : -1)), pending: true }
    setChanges((value) => ({ ...value, [video.id]: updated }))
    request(next ? '/video/like' : '/video/unlike', {
      token: account.token, body: { video_id: video.id }, signal: controller.signal,
    }).then(() => {
      if (activeSession.current?.account_id !== account.account_id) return
      setChanges((value) => ({ ...value, [video.id]: { ...updated, pending: false } }))
      setFavorites((value) => {
        const other = value.videos.filter((item) => item.id !== video.id)
        return { ...value, videos: next ? [{ ...video, count: updated.count }, ...other] : other }
      })
    }).catch(async (error) => {
      if (controller.signal.aborted) return
      setChanges((value) => ({ ...value, [video.id]: previous }))
      if (error.status === 401) await handleSessionExpired(account)
      if (!controller.signal.aborted) notify(error.status === 401 ? '点赞操作失败，请重试。' : error.message)
    }).finally(() => {
      if (requests.current.get(video.id) === controller) requests.current.delete(video.id)
    })
    return true
  }

  function openShare(video, trigger) {
    shareTrigger.current = trigger
    setShareVideo(video)
  }

  async function share(video, { copy = false } = {}) {
    try {
      if (copy) {
        await navigator.clipboard.writeText(video.playURL)
        notify('已复制视频链接')
      } else {
        await navigator.share({ title: video.title, url: video.playURL })
      }
    } catch (error) {
      if (error.name !== 'AbortError') notify(copy ? '暂时无法复制视频链接。' : '暂时无法分享视频链接。')
    }
  }

  async function removeVideo(video) {
    const account = activeSession.current
    if (!account || video.authorID !== account.account_id) throw new Error('只能删除自己发布的视频。')
    try {
      await deleteVideo(video.id, account.token)
    } catch (error) {
      if (error.status === 401) await handleSessionExpired(account)
      throw error
    }
    setDeletedVideoIDs((ids) => new Set(ids).add(video.id))
    setCommentVideo((current) => current?.id === video.id ? null : current)
    setPreviewVideo((current) => current?.id === video.id ? null : current)
    setShareVideo((current) => current?.id === video.id ? null : current)
    if (author?.videoID) window.history.back()
    notify('视频已删除')
  }

  function publish() {
    setDialog(session ? 'publish' : 'account')
  }

  function openNotifications() {
    if (session) refreshNotifications()
    setDialog(session ? 'notifications' : 'account')
  }

  const closeComments = useCallback(() => {
    setCommentVideo(null)
    const trigger = commentTrigger.current
    if (trigger?.isConnected && trigger.tabIndex === 0) trigger.focus()
  }, [])

  const syncComments = useCallback((video) => {
    setCommentVideo((current) => current && video)
  }, [])

  const modalOpen = !!(dialog || shareVideo)
  useEffect(() => {
    if (!commentVideo || modalOpen) return
    function onKeyDown(event) {
      if (event.key === 'Escape') closeComments()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [commentVideo, modalOpen, closeComments])

  function openComments(video, trigger) {
    if (commentVideo?.id === video.id) {
      closeComments()
      return
    }
    commentTrigger.current = trigger
    setCommentVideo(video)
  }

  function openAuthor(id) {
    setCommentVideo(null)
    setShareVideo(null)
    if (author?.id === id) {
      if (author.videoID) window.history.back()
      return
    }
    if (!author) window.history.replaceState({ ...window.history.state, section }, '')
    window.history.pushState({ fromApp: true }, '', '/?author=' + id)
    setAuthor({ id })
  }

  function playAuthorWork(video) {
    window.history.pushState({ ...window.history.state, authorVideoID: video.id }, '')
    setAuthor({ ...author, videoID: video.id })
  }

  function changeSection(next) {
    if ((author || section === 'search') && next !== 'search') {
      const url = new URL(window.location.href)
      url.searchParams.delete('author')
      url.searchParams.delete('q')
      window.history.pushState({ section: next }, '', url)
      setKeyword('')
    }
    if (section === 'history' && next !== 'history') flushHistory()
    if (author || next !== section || previewVideo) setCommentVideo(null)
    setAuthor(null)
    setPreviewVideo(null)
    setSection(next)
  }

  function submitSearch(query) {
    const url = new URL(window.location.href)
    url.searchParams.delete('author')
    url.searchParams.set('q', query)
    if (!author && section !== 'search') window.history.replaceState({ section }, '')
    if (author || query !== keyword) window.history.pushState({}, '', url)
    else if (previewVideo) window.history.replaceState({}, '', url)
    setKeyword(query)
    setSearchRevision((value) => value + 1)
    setCommentVideo(null)
    changeSection('search')
  }

  function playSearchResult(video) {
    window.history.pushState({ searchVideoID: video.id }, '')
    setPreviewVideo(video)
  }

  useEffect(() => {
    function navigate(event) {
      const nextAuthor = authorFromURL()
      setAuthor(nextAuthor)
      if (!nextAuthor) {
        const query = queryFromURL()
        const nextSection = query ? 'search' : event.state?.section || 'latest'
        setKeyword(query)
        setSection(nextSection)
        // The player under an author page is still mounted at its previous position.
        if (!author || nextSection !== section || query !== keyword) {
          const restorePlayer = query && query === keyword && event.state?.searchVideoID
          setPreviewVideo(restorePlayer ? { id: event.state.searchVideoID } : null)
        }
      }
      setCommentVideo(null)
      setShareVideo(null)
      setDialog('')
    }
    window.addEventListener('popstate', navigate)
    return () => window.removeEventListener('popstate', navigate)
  }, [author, section, keyword])

  function goBack() {
    if (author && !author.videoID && !window.history.state?.fromApp) changeSection('latest')
    else if (author || section === 'search') window.history.back()
    else changeSection(section)
  }

  useEffect(() => {
    if ((!author && (section !== 'search' || !previewVideo)) || commentVideo || modalOpen) return
    function back(event) {
      if (event.key === 'Escape' && !event.isComposing && !event.target.closest?.('.video-search')) goBack()
    }
    window.addEventListener('keydown', back)
    return () => window.removeEventListener('keydown', back)
  }, [author, section, previewVideo, commentVideo, modalOpen])

  function openProfile() {
    if (session) changeSection('profile')
    else setDialog('account')
  }

  function refreshHistory() {
    setHistoryRevision((revision) => revision + 1)
  }

  function refreshProfile() {
    setProfileRevision((revision) => revision + 1)
  }

  const notificationLabel = unreadNotifications > 0 ? `通知，${unreadNotifications} 条未读` : '通知'
  const unreadBadge = unreadNotifications > 0 && <span className="notification-badge" aria-hidden="true">
    {unreadNotifications > 99 ? '99+' : unreadNotifications}
  </span>
  const likedSection = section === 'liked'
  const historySection = section === 'history'
  const profileSection = section === 'profile'
  const followSection = section === 'follow'
  const popularSection = section === 'popularity'
  const searchSection = section === 'search'
  // 读首页时沿着 latest → feedSource → source → visibleVideos 追踪数据。
  // 单条预览和“我的点赞”有自己的数据源，最后统一过滤已删除的视频。
  const feedSource = popularSection ? popularVideos : followSection ? followingVideos : latest
  const preview = useMemo(() => previewVideo && { videos: [previewVideo] }, [previewVideo])
  const source = preview || (likedSection ? favorites : feedSource)
  const visibleVideos = useMemo(() => source.videos.filter((video) => !deletedVideoIDs.has(video.id)),
    [source.videos, deletedVideoIDs])
  const { load, hasMore, pending, error } = feedSource
  const canLoadFeed = !preview && (section === 'latest' || popularSection || (followSection && !!session))

  // 过滤后没有可见视频时，Feed 不会挂载，改由 App 继续翻页。
  useEffect(() => {
    if (canLoadFeed && !visibleVideos.length && hasMore && !pending && !error) {
      load(false)
    }
  }, [canLoadFeed, visibleVideos.length, hasMore, pending, error, load])

  const visible = { ...source, videos: visibleVideos }
  const refreshDisabled = author ? false : historySection || profileSection
    ? !session
    : (!searchSection && visible.pending) || ((likedSection || followSection) && !session)
  const sectionTitle = { latest: '最新视频', popularity: '热门视频', follow: '关注视频', liked: '我的点赞', history: '观看记录', profile: '个人主页', search: '搜索结果' }[section]
  const previewing = author ? author.videoID : previewVideo
  const pageTitle = author ? '作者主页' : sectionTitle
  const backLabel = author && !previewing ? '返回上一页' : '返回' + pageTitle
  const refreshLabel = author || profileSection ? '刷新' + pageTitle : '刷新列表'
  // 把多处播放器共用的属性（props）放在一起。Feed 用 getLike 读取状态，点击时通过 onLike 调回 like。
  const feedProps = {
    audio, onVolume: changeVolume, onMute: () => setAudio((current) => ({ ...current, muted: !current.muted })),
    modalOpen, getLike, onLike: like, onShare: openShare, shareVideoID: shareVideo?.id, onComments: openComments,
    getFollow, onFollow: followAuthor, onAuthor: openAuthor, getComments, commentsVideoID: commentVideo?.id, onActiveVideo: syncComments,
    watchAccountID: session?.account_id, onWatch: recordWatch,
  }
  const baseFeedProps = author ? { ...feedProps, modalOpen: true, onActiveVideo: null } : feedProps
  // 切换视频时 key 随之改变，React 会重新创建评论面板，清空上一条视频的草稿和列表。
  const comments = commentVideo && <>
    <div className="comments-scrim" aria-hidden="true" onClick={closeComments} />
    <Comments key={commentVideo.id} video={commentVideo} session={session} onClose={closeComments} onAuthor={openAuthor}
      commentCount={getComments(commentVideo).commentCount} onCountChange={syncCommentCount}
      onSignIn={() => setDialog('account')} onSessionExpired={handleSessionExpired} />
  </>
  const profileProps = {
    session, revision: profileRevision, deletedVideoIDs, feedProps, onRetry: refreshProfile, onPublish: publish,
    onSignIn: () => setDialog('account'), onManage: () => setDialog('account'), onSessionExpired: handleSessionExpired,
  }
  const currentSection = author ? '' : section
  const feedNav = (compact = false) => <>
    <button className={'nav-item ' + (currentSection === 'latest' ? 'selected' : '')} onClick={() => changeSection('latest')}
      aria-label="最新视频" aria-current={currentSection === 'latest' ? 'page' : undefined}><Compass size={22} /><span>{compact ? '最新' : '最新视频'}</span></button>
    <button className={'nav-item ' + (currentSection === 'popularity' ? 'selected' : '')} onClick={() => changeSection('popularity')}
      aria-label="热门视频" aria-current={currentSection === 'popularity' ? 'page' : undefined}><Flame size={22} /><span>{compact ? '热门' : '热门视频'}</span></button>
    <button className={'nav-item ' + (currentSection === 'follow' ? 'selected' : '')} onClick={() => changeSection('follow')}
      aria-label="关注视频" aria-current={currentSection === 'follow' ? 'page' : undefined}><UsersRound size={22} /><span>{compact ? '关注' : '关注视频'}</span></button>
    <button className={'nav-item ' + (currentSection === 'liked' ? 'selected' : '')} onClick={() => changeSection('liked')}
      aria-label="我的点赞" aria-current={currentSection === 'liked' ? 'page' : undefined}><Heart size={22} /><span>{compact ? '点赞' : '我的点赞'}</span></button>
    <button className={'nav-item ' + (currentSection === 'history' ? 'selected' : '')} onClick={() => changeSection('history')}
      aria-label="观看记录" aria-current={currentSection === 'history' ? 'page' : undefined}><History size={22} /><span>{compact ? '记录' : '观看记录'}</span></button>
  </>
  const brand = <a className="brand" href="/" aria-label="影流首页">
    <span className="brand-mark"><Play size={18} fill="currentColor" aria-hidden="true" /></span>
    <span>影流</span>
  </a>

  return <div className="shell">
    <aside className="sidebar">
      {brand}
      <nav className="side-nav" aria-label="主导航">{feedNav()}
        <button className="nav-item notification-nav" aria-label={notificationLabel} aria-haspopup="dialog" onClick={openNotifications}>
          <Bell size={22} /><span>通知</span>{unreadBadge}
        </button>
      </nav>
      <button className="primary publish-button" aria-label="发布视频" onClick={publish}><Plus size={21} /><span>发布视频</span></button>
      <div className="sidebar-bottom">
        <button className="nav-item appearance-nav" aria-label="外观设置" aria-haspopup="dialog" onClick={() => setDialog('appearance')}>
          <SunMoon size={22} /><span>外观</span>
        </button>
        <button className={'profile-button' + (currentSection === 'profile' && session ? ' selected' : '')}
          aria-label={session ? '个人主页' : '登录账号'} title={session ? '个人主页' : undefined}
          aria-current={currentSection === 'profile' && session ? 'page' : undefined}
          aria-haspopup={session ? undefined : 'dialog'} onClick={openProfile}>
          <span className="avatar">{session ? Array.from(session.username || '用')[0] : <UserRound size={20} />}</span>
          <strong>{session?.username || '登录账号'}</strong>
          {!session && <LogIn size={17} />}
        </button>
      </div>
    </aside>
    <main className="main">
      <header className="feed-header">
        <div className="header-title">
          {author || previewing ? <div className="history-back"><button className="icon-button" type="button" autoFocus
            aria-label={backLabel} title={backLabel} onClick={goBack}><ArrowLeft size={20} /></button></div>
            : <div className="mobile-brand">{brand}</div>}
          <h1>{pageTitle}</h1>
        </div>
        <SearchBar key={session?.account_id} accountID={session?.account_id} keyword={author ? '' : keyword}
          latest={latest.videos.filter((video) => !deletedVideoIDs.has(video.id))} onSearch={submitSearch} />
        <div className="header-actions">
          <button className="icon-button mobile-appearance" aria-label="外观设置" aria-haspopup="dialog" onClick={() => setDialog('appearance')}>
            <SunMoon size={18} />
          </button>
          <button className="icon-button mobile-notification" aria-label={notificationLabel} aria-haspopup="dialog" onClick={openNotifications}>
            <Bell size={18} />{unreadBadge}
          </button>
          {!previewing && <button className="icon-button header-refresh"
            aria-label={refreshLabel} title={refreshLabel}
            disabled={refreshDisabled} onClick={() => {
              if (author) return refreshProfile()
              if (searchSection) {
                setSearchRevision((value) => value + 1)
                return
              }
              if (profileSection) {
                refreshProfile()
                return
              }
              setCommentVideo(null)
              setCommentCounts({})
              if (historySection) refreshHistory()
              else if (likedSection) loadFavorites()
              else load(true)
            }}><RefreshCw size={18} /></button>}
        </div>
      </header>
      {/* 从这里看页面分支。默认首页有数据时渲染 Feed，其他情况显示加载、错误或空列表提示。 */}
      <div className="page-stack">
        <div className="page-base" inert={author ? '' : undefined}>
          {profileSection && !previewVideo ? <Profile key={session?.account_id} {...profileProps} onPlay={setPreviewVideo} />
            : <div className={'watch-layout' + (!author && commentVideo ? ' has-comments' : '')}>
              {searchSection ? <SearchResults key={searchRevision + ':' + keyword} keyword={keyword} deletedVideoIDs={deletedVideoIDs}
                onPlay={playSearchResult} previewVideo={previewVideo} feedProps={baseFeedProps}
                session={session} onSignIn={() => setDialog('account')} onSessionExpired={handleSessionExpired} />
                : historySection && !previewVideo ? <WatchHistory key={session?.account_id} session={session}
                flushHistory={flushHistory} revision={historyRevision} onRetry={refreshHistory}
                onPlay={setPreviewVideo} onAuthor={openAuthor} deletedVideoIDs={deletedVideoIDs}
                onSignIn={() => setDialog('account')} onDiscover={() => changeSection('latest')}
                onSessionExpired={handleSessionExpired} />
                : likedSection && !session ? <EmptyFeed icon={Heart} title="登录后查看点赞" action="登录" onAction={() => setDialog('account')} />
                : followSection && !session ? <EmptyFeed icon={UsersRound} title="登录后查看关注视频" action="登录" onAction={() => setDialog('account')} />
                : visible.videos.length > 0 ? <Feed key={section + ':' + feedVersion} {...visible} {...baseFeedProps}
                  loadMore={() => likedSection ? loadFavorites() : load(false)} />
                : visible.pending ? <div className="loading-feed" role="status" aria-label="正在加载视频"><div /></div>
                : visible.error ? <EmptyFeed icon={WifiOff} title="视频加载失败" detail={visible.error} action="重试"
                  onAction={() => likedSection ? loadFavorites() : load(true)} />
                : popularSection ? <EmptyFeed icon={Flame} title="暂时没有新的热门视频" action="看最新视频"
                  onAction={() => changeSection('latest')} />
                : followSection ? <EmptyFeed icon={UsersRound} title="关注的人暂时没有新视频" action="看最新视频"
                  onAction={() => changeSection('latest')} />
                : <EmptyFeed icon={likedSection ? Heart : Clapperboard}
                  title={likedSection ? '还没有点赞的视频' : '还没有视频'}
                  action={likedSection ? '去发现' : '发布视频'}
                  onAction={likedSection ? () => changeSection('latest') : publish} />}
              {!author && comments}
            </div>}
        </div>
        {author && <Profile key={author.id} {...profileProps} authorID={author.id} videoID={author.videoID}
          onPlay={playAuthorWork}>{comments}</Profile>}
      </div>
      <nav className="mobile-nav" aria-label="移动端导航">
        {feedNav(true)}
        <button className="nav-item mobile-create" onClick={publish}><span className="create-mark"><Plus size={22} /></span><span>发布</span></button>
        <button className={'nav-item' + (currentSection === 'profile' && session ? ' selected' : '')}
          aria-current={currentSection === 'profile' && session ? 'page' : undefined} onClick={openProfile}>
          <UserRound size={21} /><span>{session ? '我' : '登录'}</span>
        </button>
      </nav>
    </main>
    {notice && <div className="toast" role="status">{notice}</div>}
    {shareVideo && <ShareDialog video={shareVideo} anchor={shareTrigger.current}
      canDelete={!!session && shareVideo.authorID === session.account_id}
      onAuthor={openAuthor} onShare={share} onDelete={removeVideo} close={() => setShareVideo(null)} />}
    {dialog === 'appearance' && <AppearanceDialog value={appearance} onChange={updateAppearance} close={() => setDialog('')} />}
    {dialog === 'account' && <AccountDialog session={session} onSession={updateSession}
      onRefresh={refreshSession} onLogout={logout} close={() => setDialog('')} />}
    {dialog === 'notifications' && session && <NotificationDialog key={session.account_id} token={session.token}
      revision={notificationRevision} unread={unreadNotifications} refresh={refreshNotifications} close={() => setDialog('')} />}
    {dialog === 'publish' && session && <PublishDialog session={session} close={() => setDialog('')} onPublished={(video) => {
      setDialog('')
      setCommentVideo(null)
      changeSection('latest')
      setFeedVersion((value) => value + 1)
      latest.load(true, video)
      notify('视频已发布')
    }} />}
  </div>
}

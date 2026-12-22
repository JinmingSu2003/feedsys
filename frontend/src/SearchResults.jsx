import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Check, ChevronDown, Film, Heart, LoaderCircle, Plus, SearchX, SlidersHorizontal, WifiOff } from 'lucide-react'
import { AuthorLink } from './AuthorLink'
import { searchVideos } from './api'
import { EmptyFeed, Feed } from './Feed'
import { Highlight } from './SearchBar'
import { SearchChat } from './SearchChat'
import { VideoCover } from './VideoCover'

const formatCount = new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 })
const dateFormat = new Intl.DateTimeFormat('zh-CN', { month: '2-digit', day: '2-digit' })

// One instance per submitted query. An empty page can still have a cursor when indexed videos were deleted.
function useResults(keyword) {
  const [page, setPage] = useState({ videos: [], pending: true, cursor: null, error: '' })
  const request = useRef(null)
  const fetchPage = useCallback(async (cursor) => {
    if (request.current) return
    const controller = new AbortController()
    request.current = controller
    setPage((current) => ({ ...current, pending: true, error: '' }))
    try {
      const result = await searchVideos(keyword, { cursor, signal: controller.signal })
      if (controller.signal.aborted) return
      setPage((current) => {
        const videos = new Map(current.videos.map((video) => [video.id, video]))
        for (const video of result.videos) {
          if (!videos.has(video.id)) videos.set(video.id, video)
        }
        return { videos: [...videos.values()], pending: false, cursor: result.cursor, error: '' }
      })
    } catch (error) {
      if (!controller.signal.aborted) setPage((current) => ({
        ...current, pending: false, error: error instanceof TypeError ? '网络连接失败，请稍后重试。' : error.message,
      }))
    } finally {
      if (request.current === controller) request.current = null
    }
  }, [keyword])

  useEffect(() => {
    fetchPage(null)
    return () => {
      request.current?.abort()
      request.current = null
    }
  }, [fetchPage])

  const load = useCallback(() => fetchPage(page.cursor), [fetchPage, page.cursor])
  return { ...page, load }
}

function VideoResult({ video, keyword, like, onPlay, onAuthor }) {
  const [preview, setPreview] = useState(false)
  const timer = useRef()
  useEffect(() => () => clearTimeout(timer.current), [])
  const date = new Date(video.create_time)
  const title = video.title || '未命名视频'

  return <>
    <button className="search-video" data-video-id={video.id} type="button" disabled={!video.playURL}
      aria-label={video.playURL ? '播放 ' + title : title + '，暂时无法播放'}
      onPointerEnter={(event) => {
        if (event.pointerType === 'mouse' && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
          timer.current = setTimeout(() => setPreview(true), 400)
        }
      }} onPointerLeave={() => {
        clearTimeout(timer.current)
        setPreview(false)
      }} onClick={() => {
        clearTimeout(timer.current)
        setPreview(false)
        onPlay(video)
      }}>
      <VideoCover video={video} className="search-cover" fallback={<Film size={30} strokeWidth={1.4} />}>
        {preview && <video className="cover-media search-preview" src={video.playURL} autoPlay loop muted playsInline
          onPlaying={(event) => { event.currentTarget.style.opacity = '1' }} onError={() => setPreview(false)} />}
        <span className="search-cover-stats"><Heart size={17} fill={like.liked ? 'var(--heart)' : 'none'} />
          {formatCount.format(like.count)}</span>
      </VideoCover>
      <strong title={title}><Highlight text={title} keyword={keyword} /></strong>
    </button>
    <span className="search-byline">
      <AuthorLink id={video.authorID} name={video.author} onAuthor={onAuthor}>
        @<Highlight text={video.author} keyword={keyword} />
      </AuthorLink>
      {Number.isFinite(date.getTime()) && <time dateTime={date.toISOString()} title={date.toLocaleDateString('zh-CN')}>
        {date.getFullYear() === new Date().getFullYear() ? dateFormat.format(date) : date.toLocaleDateString('zh-CN')}
      </time>}
    </span>
  </>
}

function RelatedAuthors({ videos, keyword, onPlay, onAuthor, getFollow, onFollow }) {
  const authors = new Map()
  for (const video of videos) {
    const key = video.authorID ?? video.author
    if (!authors.has(key)) authors.set(key, [])
    authors.get(key).push(video)
  }
  return <ul className="search-authors">
    {[...authors].map(([key, works]) => {
      const { author, authorID } = works[0]
      const follow = getFollow(authorID)
      return <li key={key}>
        <div className="search-author-info">
          <AuthorLink className="search-author-link" id={authorID} name={author} onAuthor={onAuthor}>
            <span className="avatar">{Array.from(author)[0]}</span>
            <strong><Highlight text={author} keyword={keyword} /></strong>
          </AuthorLink>
          {follow && <button type="button" className={follow.followed ? 'secondary' : 'primary'}
            disabled={follow.pending} onClick={() => onFollow(authorID)}>
            {follow.followed ? <Check size={15} /> : <Plus size={15} />}
            {follow.retry ? '重试' : follow.followed ? '已关注' : '关注'}
          </button>}
        </div>
        <div className="search-author-works">
          {works.map((video) => <button key={video.id} type="button" data-video-id={video.id} aria-label={'播放 ' + video.title}
            title={video.title} disabled={!video.playURL} onClick={() => onPlay(video)}>
            <VideoCover video={video} className="search-cover" fallback={<Film size={18} />} />
          </button>)}
        </div>
      </li>
    })}
  </ul>
}

export function SearchResults({ keyword, deletedVideoIDs, onPlay, previewVideo, feedProps, session, onSignIn, onSessionExpired }) {
  const { videos, pending, error, cursor, load } = useResults(keyword)
  const [guestQuestion, setGuestQuestion] = useState('')
  useEffect(() => {
    if (session) setGuestQuestion('')
  }, [session])
  const [authors, setAuthors] = useState(false)
  const [order, setOrder] = useState('relevance')
  const panel = useRef(null)
  const more = useRef(null)
  const position = useRef(null)
  const visible = useMemo(() => {
    const list = videos.filter((video) => !deletedVideoIDs.has(video.id))
    if (order === 'latest') list.sort((a, b) => Date.parse(b.create_time) - Date.parse(a.create_time))
    if (order === 'likes') list.sort((a, b) => b.count - a.count)
    return list
  }, [videos, deletedVideoIDs, order])

  useEffect(() => {
    if (previewVideo || !cursor || error || pending || !more.current) return
    // Appending a page can reorder sorted results or add to a single author's row.
    if (visible.length && (authors || order !== 'relevance')) return
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) load()
    }, { root: panel.current, rootMargin: '0px 0px 260px' })
    observer.observe(more.current)
    return () => observer.disconnect()
  }, [authors, cursor, error, load, order, pending, previewVideo, visible.length])

  useLayoutEffect(() => {
    if (previewVideo || !panel.current || !position.current) return
    panel.current.scrollTop = position.current.top
    const card = panel.current.querySelector(`[data-video-id="${position.current.id}"]`)
    card?.focus({ preventScroll: true })
    if (authors && card) card.parentElement.scrollLeft = position.current.left
  }, [previewVideo, authors])

  function play(video) {
    const card = panel.current.querySelector(`[data-video-id="${video.id}"]`)
    position.current = { top: panel.current.scrollTop, id: video.id, left: card?.parentElement.scrollLeft }
    onPlay(video)
  }

  const initialIndex = previewVideo ? visible.findIndex((video) => video.id === previewVideo.id) : -1
  const playing = initialIndex >= 0
  const empty = !visible.length && !pending && !cursor
  return <>
    <section className="search-results" aria-label={'“' + keyword + '”的搜索结果'} hidden={playing}>
      <div className="search-toolbar">
        {['视频', '相关作者'].map((label, index) => <button type="button" key={label}
          aria-pressed={authors === (index === 1)} onClick={() => {
            position.current = null
            setAuthors(index === 1)
            panel.current.scrollTop = 0
          }}>{label}</button>)}
        {!authors && <label className="search-sort">
          <SlidersHorizontal size={15} />
          <select value={order} aria-label="视频排序" onChange={(event) => {
            setOrder(event.target.value)
            panel.current.scrollTop = 0
          }}>
            <option value="relevance">综合排序</option>
            <optgroup label="仅排序已加载的视频">
              <option value="latest">最新发布</option>
              <option value="likes">最多点赞</option>
            </optgroup>
          </select>
          <ChevronDown size={14} />
        </label>}
      </div>
      <div ref={panel} className="search-scroll" aria-busy={pending}>
        <SearchChat key={session?.account_id ?? 'guest'} session={session} keyword={keyword} videos={visible}
          hidden={authors || playing} loading={pending && !visible.length}
          initialDraft={session ? guestQuestion : ''} onSessionExpired={onSessionExpired}
          onSignIn={(question) => { setGuestQuestion(question); onSignIn() }} />
        {empty && error ? <EmptyFeed icon={WifiOff} title="搜索失败" detail={error} action="重试" onAction={load} />
          : empty ? <EmptyFeed icon={SearchX} title="没有找到相关视频" detail="试试更短的关键词，或搜索作者名。" />
          : authors ? <RelatedAuthors videos={visible} keyword={keyword} getFollow={feedProps.getFollow}
          onFollow={feedProps.onFollow} onPlay={play} onAuthor={feedProps.onAuthor} />
          : <ul className="search-grid">
            {visible.map((video) => <li key={video.id}>
              <VideoResult video={video} keyword={keyword} like={feedProps.getLike(video)} onPlay={play} onAuthor={feedProps.onAuthor} />
            </li>)}
            {pending && !visible.length && Array.from({ length: 8 }, (_, i) => <li key={i} aria-hidden="true" className="search-skeleton">
              <span className="search-cover" /><span /><span />
            </li>)}
          </ul>}
        {!empty && <div className="search-more" ref={more} role="status">
          {error ? <><span>{error}</span><button type="button" className="secondary" onClick={load}>重试</button></>
            : pending ? <><LoaderCircle size={18} />正在搜索…</>
            : cursor ? <button className="secondary" type="button" onClick={load}>加载更多</button> : '没有更多了'}
        </div>}
      </div>
    </section>
    {playing && <Feed {...feedProps} videos={visible} initialIndex={initialIndex}
      hasMore={!!cursor && order === 'relevance'} pending={pending} error={error} loadMore={load} />}
  </>
}

import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import {
  Check, ChevronDown, ChevronUp, Film, Heart, LoaderCircle, MessageCircle, Pause, Play, Plus, RefreshCw, Share2, VideoOff, Volume2, VolumeX,
} from 'lucide-react'
import { AuthorLink } from './AuthorLink'
import { VideoCover } from './VideoCover'

const formatCount = new Intl.NumberFormat('zh-CN', { notation: 'compact' })

function formatTime(seconds) {
  const total = Math.floor(seconds)
  const hours = Math.floor(total / 3600)
  const minutes = String(Math.floor(total / 60) % 60).padStart(2, '0')
  const remainder = String(total % 60).padStart(2, '0')
  return hours ? `${hours}:${minutes}:${remainder}` : `${minutes}:${remainder}`
}

export function EmptyFeed({ icon: Icon = Film, title, detail, action, onAction }) {
  return <section className="empty-feed" role="status">
    <span className="empty-icon"><Icon size={31} strokeWidth={1.5} /></span>
    <h2>{title}</h2>
    {detail && <p>{detail}</p>}
    {action && <button className="primary" onClick={onAction}>{action}</button>}
  </section>
}

// VideoCard 负责单条视频。进度等播放状态留在卡片内，点赞数等共享数据由父组件传入。
function VideoCard({ video, near, selected, active, audio, onVolume, onMute, liked, count, commentCount = 0, pending, onLike,
  follow, onFollow, onAuthor, onShare, shareOpen, onComments, commentsOpen, watchAccountID, onWatch }) {
  const player = useRef(null)
  const manuallyPaused = useRef(false)
  const watchedBy = useRef(null)
  const tap = useRef(0)
  const burstTimer = useRef(0)
  const [playing, setPlaying] = useState(false)
  const [broken, setBroken] = useState(false)
  const [noPicture, setNoPicture] = useState(false)
  const [hasStartedPlaying, setHasStartedPlaying] = useState(false)
  const [burst, setBurst] = useState(null)
  const [currentTime, setCurrentTime] = useState(0)
  const [duration, setDuration] = useState(0)
  const { volume, muted } = audio

  useEffect(() => {
    if (player.current) player.current.volume = volume / 100
  }, [near, volume, video.playURL])

  // ref={player} 让这里能操作真实的 <video>。弹窗关闭时，保留用户之前手动暂停的选择。
  useEffect(() => {
    if (!selected) manuallyPaused.current = false
    const element = player.current
    if (!element) return
    if (active && !manuallyPaused.current) {
      element.play().catch(() => setPlaying(false))
    } else {
      element.pause()
    }
    return () => element.pause()
  }, [active, near, selected, video.playURL])

  useEffect(() => () => {
    clearTimeout(tap.current)
    clearTimeout(burstTimer.current)
  }, [])

  useEffect(() => {
    if (!selected || !watchAccountID) watchedBy.current = null
  }, [selected, watchAccountID])

  function toggle() {
    const element = player.current
    if (!element || !active) return
    clearTimeout(tap.current)
    tap.current = 0
    manuallyPaused.current = !element.paused
    if (manuallyPaused.current) element.pause()
    else element.play().catch(() => setPlaying(false))
  }

  function seek(event) {
    if (!player.current || !duration) return
    const position = Number(event.currentTarget.value)
    player.current.currentTime = position
    setCurrentTime(position)
  }

  function showHeart(x = 50, y = 46) {
    clearTimeout(burstTimer.current)
    setBurst({ x, y, id: performance.now() })
    burstTimer.current = window.setTimeout(() => setBurst(null), 720)
  }

  // 第一次点击先等 245 毫秒，期间再次点击就取消播放切换，改为点赞。
  function tapVideo(event) {
    if (event.detail === 0) return toggle()
    if (tap.current) {
      clearTimeout(tap.current)
      tap.current = 0
      if (onLike(video, true)) {
        const rect = event.currentTarget.getBoundingClientRect()
        showHeart(((event.clientX - rect.left) / rect.width) * 100, ((event.clientY - rect.top) / rect.height) * 100)
      }
      return
    }
    tap.current = window.setTimeout(() => {
      tap.current = 0
      toggle()
    }, 245)
  }

  const workable = !!video.playURL && !broken
  const showControls = near && workable
  const showCover = !selected || !workable || noPicture || !hasStartedPlaying
  const position = duration ? Math.min(currentTime, duration) : currentTime
  const currentLabel = formatTime(position)
  const durationLabel = duration ? formatTime(duration) : '--:--'
  const playLabel = playing ? '暂停视频' : '播放视频'
  const muteLabel = muted ? '开启声音' : '静音'
  const volumeLevel = muted ? 0 : volume
  const checkPicture = (event) => setNoPicture(event.currentTarget.videoWidth === 0)
  const FollowIcon = follow?.pending ? LoaderCircle : follow?.retry ? RefreshCw : follow?.followed ? Check : Plus
  const followLabel = follow?.retry ? '重新加载关注状态' : `${follow?.followed ? '取消关注' : '关注'} ${video.author}`

  return <div className={'player-layout' + (showControls ? ' has-controls' : '')}>
    <article className="player" aria-label={video.title}>
      <div className="player-backdrop" aria-hidden="true" />
      {showControls && <video
        ref={player}
        className="video-media"
        src={video.playURL}
        poster={video.coverURL || undefined}
        muted={muted}
        loop
        playsInline
        preload={active ? 'auto' : 'metadata'}
        onLoadStart={() => {
          setNoPicture(false)
          setHasStartedPlaying(false)
          setCurrentTime(0)
          setDuration(0)
        }}
        onDurationChange={(event) => {
          const length = event.currentTarget.duration
          setDuration(Number.isFinite(length) && length > 0 ? length : 0)
        }}
        onLoadedMetadata={checkPicture}
        onResize={checkPicture}
        onPlay={() => setPlaying(true)}
        onPlaying={() => {
          setHasStartedPlaying(true)
          if (!active || !watchAccountID || watchedBy.current === watchAccountID) return
          watchedBy.current = watchAccountID
          onWatch(video.id, watchAccountID)
        }}
        onPause={() => setPlaying(false)}
        onError={() => setBroken(true)}
        onTimeUpdate={(event) => setCurrentTime(event.currentTarget.currentTime)}
      />}
      {showCover && <VideoCover video={video} className="player-cover" fallback={<span className="video-placeholder">
        <Film size={43} strokeWidth={1.4} />
      </span>} />}
      {!workable && <div className="unavailable"><VideoOff size={25} /><span>暂时无法播放</span></div>}
      <div className="player-shade" aria-hidden="true" />
      {workable && <button className="video-tap" tabIndex={active ? 0 : -1}
        aria-label={playLabel} onClick={tapVideo}>
        {active && !playing && <span className="center-play"><Play fill="currentColor" size={30} /></span>}
      </button>}
      {active && workable && noPicture && <p className="media-note" role="status">当前浏览器无法显示视频画面</p>}
      {burst && <span aria-hidden="true" key={burst.id} className="heart-burst" style={{ left: burst.x + '%', top: burst.y + '%' }}>
        <Heart size={91} strokeWidth={1.4} fill="currentColor" />
      </span>}
      <div className="video-caption">
        <div className="video-author">
          <AuthorLink className="video-author-link" id={video.authorID} name={video.author}
            onAuthor={onAuthor} tabIndex={active ? 0 : -1}>
            <span className="avatar small" aria-hidden="true">{Array.from(video.author)[0]}</span>
            <span className="video-author-name">@{video.author}</span>
          </AuthorLink>
          {follow && <button type="button" className={'video-follow' + (follow.followed || follow.retry ? ' is-subtle' : '')}
            tabIndex={active ? 0 : -1} disabled={!active || follow.pending} aria-busy={follow.pending}
            aria-label={followLabel} title={followLabel} onClick={() => onFollow(video.authorID)}>
            <FollowIcon size={14} aria-hidden="true" />{follow.retry ? '重试' : follow.followed ? '已关注' : '关注'}
          </button>}
        </div>
        <h2>{video.title || '未命名视频'}</h2>
        {video.description && !video.description.startsWith('feed-seed:') && <p>{video.description}</p>}
      </div>
      {showControls && <div className="video-controls" role="group" aria-label="播放控制">
        <input className="player-range video-progress" type="range" min="0" max={duration || 1} step="any"
          value={duration ? position : 0} style={{ '--range-fill': `${duration ? position / duration * 100 : 0}%` }}
          disabled={!duration} tabIndex={active ? 0 : -1} aria-label="播放进度"
          aria-valuetext={`${currentLabel} / ${durationLabel}`} onChange={seek} />
        <div className="video-control-row">
          <button type="button" className="video-control-button" onClick={toggle} tabIndex={active ? 0 : -1}
            aria-label={playLabel} title={playLabel}>
            {playing ? <Pause size={19} fill="currentColor" /> : <Play size={19} fill="currentColor" />}
          </button>
          <span className="video-time">{currentLabel} / {durationLabel}</span>
          <div className="video-volume">
            <button type="button" className="video-control-button" onClick={onMute} tabIndex={active ? 0 : -1}
              aria-label={muteLabel} title={muteLabel}>
              {muted ? <VolumeX size={19} /> : <Volume2 size={19} />}
            </button>
            <input className="player-range volume-slider" type="range" min="0" max="100" value={volumeLevel}
              style={{ '--range-fill': `${volumeLevel}%` }} tabIndex={active ? 0 : -1} aria-label="音量"
              aria-valuetext={`${volumeLevel}%`} onChange={(event) => onVolume(Number(event.currentTarget.value))} />
          </div>
        </div>
      </div>}
    </article>
    <div className="actions">
      {/* 爱心按钮传入目标状态 !liked，双击画面则始终传 true。两处最终都调用 App 的 like。 */}
      <button className={'action-button ' + (liked ? 'is-liked' : '')}
        aria-label={liked ? '取消点赞' : '点赞'} aria-pressed={liked} aria-busy={pending}
        disabled={pending} tabIndex={active ? 0 : -1}
        onClick={() => {
          if (onLike(video, !liked) && !liked) showHeart()
        }}>
        <span className="action-icon"><Heart size={25} strokeWidth={1.9} fill={liked ? 'currentColor' : 'none'} /></span>
        <span>{formatCount.format(count)}</span>
      </button>
      <button className={'action-button' + (commentsOpen ? ' is-open' : '')}
        tabIndex={active ? 0 : -1} aria-label={`评论，${commentCount} 条`} aria-expanded={commentsOpen}
        onClick={(event) => onComments(video, event.currentTarget)}>
        <span className="action-icon"><MessageCircle size={24} /></span>
        <span>{formatCount.format(commentCount)}</span>
      </button>
      <button className={'action-button' + (shareOpen ? ' is-open' : '')}
        onClick={(event) => onShare(video, event.currentTarget)}
        disabled={!video.playURL && !(watchAccountID && video.authorID === watchAccountID)}
        tabIndex={active ? 0 : -1} aria-label="分享视频" aria-haspopup="dialog" aria-expanded={shareOpen}>
        <span className="action-icon"><Share2 size={23} /></span><span>分享</span>
      </button>
    </div>
  </div>
}

export function Feed({ videos, initialIndex = 0, pending, hasMore, error, loadMore, audio, onVolume, onMute, modalOpen, getLike, getComments,
  onLike, getFollow, onFollow, onAuthor, onShare, shareVideoID, onComments, commentsVideoID, onActiveVideo, watchAccountID, onWatch }) {
  const scroll = useRef(null)
  const [index, setIndex] = useState(initialIndex)
  const [pageVisible, setPageVisible] = useState(() => !document.hidden)
  const activeIndex = Math.min(index, Math.max(0, videos.length - 1))
  const activeVideo = videos[activeIndex]

  useLayoutEffect(() => {
    if (initialIndex > 0) scroll.current.scrollTop = initialIndex * scroll.current.clientHeight
  }, [initialIndex])

  useEffect(() => {
    if (activeVideo) onActiveVideo?.(activeVideo)
  }, [activeVideo, onActiveVideo])

  // 卡片至少有 65% 进入滚动区域时，将它设为当前项。切换播放和加载下一页都依赖这个索引。
  useEffect(() => {
    const viewport = scroll.current
    const observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting && entry.intersectionRatio >= 0.65) {
          setIndex(Number(entry.target.dataset.index))
        }
      }
    }, { root: viewport, threshold: 0.65 })
    viewport.querySelectorAll('.slide').forEach((slide) => observer.observe(slide))
    return () => observer.disconnect()
  }, [videos])

  // 进入最后三条时提前请求下一页，避免用户滑到底才开始等待。
  useEffect(() => {
    if (!error && !pending && hasMore && activeIndex >= videos.length - 3) loadMore()
  }, [activeIndex, error, hasMore, loadMore, pending, videos.length])

  useEffect(() => {
    const onVisibility = () => setPageVisible(!document.hidden)
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [])

  function move(delta) {
    const viewport = scroll.current
    const next = Math.max(0, Math.min(videos.length - 1, activeIndex + delta))
    viewport.scrollTo({
      top: next * viewport.clientHeight,
      behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth',
    })
    if (delta > 0 && next === activeIndex && hasMore && !pending) loadMore()
  }

  useEffect(() => {
    function handleKey(event) {
      if (modalOpen || event.altKey || event.metaKey || event.ctrlKey ||
        event.target.closest?.('input, textarea, select, [contenteditable], .comments-panel')) return
      if (['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp'].includes(event.key)) {
        event.preventDefault()
        move(event.key.endsWith('Down') ? 1 : -1)
      }
    }
    window.addEventListener('keydown', handleKey)
    return () => window.removeEventListener('keydown', handleKey)
  })

  return <div className="stage">
    <div className="feed-scroll" ref={scroll} aria-label="竖滑视频流">
      {/* map 为每条视频生成卡片。near 限制播放器只在当前及相邻卡片创建，active 控制自动播放。 */}
      {videos.map((video, position) => <div className="slide" data-index={position} key={video.id}>
        <VideoCard video={video} near={Math.abs(position - activeIndex) <= 1}
          selected={position === activeIndex}
          active={position === activeIndex && pageVisible && !modalOpen}
          audio={audio} onVolume={onVolume} onMute={onMute}
          {...getLike(video)} {...getComments?.(video)} onLike={onLike} onShare={onShare}
          follow={getFollow(video.authorID)} onFollow={onFollow} onAuthor={onAuthor}
          shareOpen={video.id === shareVideoID} onComments={onComments} commentsOpen={video.id === commentsVideoID}
          watchAccountID={watchAccountID} onWatch={onWatch} />
      </div>)}
    </div>
    {(videos.length > 1 || hasMore) && <div className="feed-navigation">
      <button onClick={() => move(-1)} disabled={activeIndex === 0} aria-label="上一条视频" title="上一条视频 (↑)"><ChevronUp size={22} /></button>
      <button onClick={() => move(1)} disabled={activeIndex === videos.length - 1 && !hasMore} aria-label="下一条视频" title="下一条视频 (↓)"><ChevronDown size={22} /></button>
    </div>}
    {error && <button className="page-retry" onClick={loadMore}>加载下一页失败，重试</button>}
    {pending && <span className="page-progress" role="status">正在加载更多…</span>}
  </div>
}

import { useEffect, useState } from 'react'
import { Film, History as HistoryIcon, Play, WifiOff } from 'lucide-react'
import { AuthorLink } from './AuthorLink'
import { listWatchHistory } from './api'
import { EmptyFeed } from './Feed'
import { VideoCover } from './VideoCover'

function HistoryCard({ video, onPlay, onAuthor }) {
  const title = video.title || '未命名视频'

  return <div className="history-card">
    <button type="button" aria-label={video.playURL ? `重播 ${title}` : `${title}，暂时无法播放`}
      disabled={!video.playURL} onClick={() => onPlay(video)}>
      <VideoCover video={video} className="history-cover" fallback={<Film size={28} strokeWidth={1.5} />}>
        {video.playURL && <span className="history-play"><Play size={16} fill="currentColor" /></span>}
      </VideoCover>
      <strong title={title}>{title}</strong>
    </button>
    <div className="history-byline">
      {video.playURL ? <AuthorLink id={video.authorID} name={video.author} onAuthor={onAuthor}>@{video.author}</AuthorLink>
        : '暂时无法播放'}
    </div>
  </div>
}

export function WatchHistory({ session, flushHistory, revision, onRetry, onPlay, onAuthor, deletedVideoIDs, onSignIn, onDiscover, onSessionExpired }) {
  const [result, setResult] = useState({ pending: true, videos: [], error: '' })

  useEffect(() => {
    if (!session) return
    const controller = new AbortController()
    const { signal } = controller
    setResult((current) => ({ ...current, pending: true, error: '' }))

    async function load() {
      try {
        await flushHistory()
        if (signal.aborted) return
        const videos = await listWatchHistory(session.token, signal)
        if (!signal.aborted) setResult({ pending: false, videos, error: '' })
      } catch (error) {
        if (signal.aborted) return
        if (error.status === 401) await onSessionExpired(session)
        if (!signal.aborted) setResult({ pending: false, videos: [], error: error.message })
      }
    }

    load()
    return () => controller.abort()
  }, [session, flushHistory, revision, onSessionExpired])

  if (!session) return <EmptyFeed icon={HistoryIcon} title="登录后查看观看记录" action="登录" onAction={onSignIn} />
  if (result.error) return <EmptyFeed icon={WifiOff} title="观看记录加载失败" detail={result.error} action="重试" onAction={onRetry} />
  const videos = result.videos.filter((video) => !deletedVideoIDs.has(video.id))
  if (!videos.length) {
    if (result.pending) return <div className="loading-feed" role="status" aria-label="正在加载观看记录"><div /></div>
    return <EmptyFeed icon={HistoryIcon} title="还没有观看记录" action="去发现" onAction={onDiscover} />
  }

  return <section className="history-panel" aria-label="最近观看的视频" aria-busy={result.pending}>
    <ul className="history-list">
      {videos.map((video) => <li key={video.id}><HistoryCard video={video} onPlay={onPlay} onAuthor={onAuthor} /></li>)}
    </ul>
  </section>
}

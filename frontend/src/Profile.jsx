import { useEffect, useState } from 'react'
import { Clapperboard, Film, Heart, Play, Plus, Settings2, UserRound, WifiOff } from 'lucide-react'
import { getMyProfile, mediaURL } from './api'
import { EmptyFeed } from './Feed'
import { VideoCover } from './VideoCover'

const formatCount = new Intl.NumberFormat('zh-CN')

function ProfileAvatar({ account }) {
  const [broken, setBroken] = useState('')
  const src = mediaURL(account.avatar_url)

  return <span className="avatar profile-avatar" aria-hidden="true">
    {src && src !== broken ? <img src={src} alt="" onError={() => setBroken(src)} />
      : Array.from(account.username || '用')[0]}
  </span>
}

function ProfileWork({ video, onPlay }) {
  const title = video.title || '未命名视频'

  return <button className="profile-work" type="button" disabled={!video.playURL}
    aria-label={video.playURL ? `播放 ${title}` : `${title}，暂时无法播放`} onClick={() => onPlay(video)}>
    <VideoCover video={video} className="profile-work-cover" fallback={<Film size={25} strokeWidth={1.5} />}>
      {video.playURL && <span className="profile-work-play"><Play size={15} fill="currentColor" /></span>}
      <span className="profile-work-likes"><Heart size={14} />{formatCount.format(video.count)}</span>
    </VideoCover>
    <span className="profile-work-title" title={title}>{title}</span>
  </button>
}

export function Profile({ session, revision, deletedVideoIDs, onRetry, onSignIn, onManage, onPlay, onPublish, onSessionExpired }) {
  const [result, setResult] = useState({ data: null, pending: true, error: '' })

  useEffect(() => {
    if (!session) return
    const controller = new AbortController()
    const { signal } = controller
    setResult((current) => ({ ...current, pending: true, error: '' }))

    async function load() {
      try {
        const data = await getMyProfile(session.token, signal)
        if (!signal.aborted) setResult({ data, pending: false, error: '' })
      } catch (error) {
        if (signal.aborted) return
        if (error.status === 401) await onSessionExpired(session)
        if (!signal.aborted) setResult((current) => ({ ...current, pending: false, error: error.message }))
      }
    }

    load()
    return () => controller.abort()
  }, [session, revision, onSessionExpired])

  if (!session) return <div className="watch-layout"><EmptyFeed icon={UserRound} title="登录后查看个人主页"
    action="登录" onAction={onSignIn} /></div>

  const { data, pending, error } = result
  const account = data?.account || { id: session.account_id, username: session.username }
  const works = data?.videos.filter((video) => !deletedVideoIDs.has(video.id)) || []
  const cover = works.find((video) => video.coverURL)?.coverURL

  return <section className="profile-view" aria-label="我的个人主页">
    <div className="profile-content">
      <div className="profile-card">
        <div className="profile-cover" aria-hidden="true">
          {cover && <img key={cover} src={cover} alt="" decoding="async"
            onError={(event) => { event.currentTarget.hidden = true }} />}
        </div>
        <div className="profile-summary">
          <ProfileAvatar account={account} />
          <div className="profile-identity">
            <h2>{account.username || '我的账号'}</h2>
            <p className="profile-id">账号 ID {account.id}</p>
          </div>
          <button className="secondary profile-settings" type="button" onClick={onManage} aria-haspopup="dialog">
            <Settings2 size={17} aria-hidden="true" /><span>账号设置</span>
          </button>
          {data && <p className="profile-bio">{account.bio?.trim() || '暂无简介'}</p>}
        </div>
        <dl className="profile-stats">
          <div><dt>关注</dt><dd>{data ? formatCount.format(data.following_count) : '—'}</dd></div>
          <div><dt>粉丝</dt><dd>{data ? formatCount.format(data.follower_count) : '—'}</dd></div>
        </dl>
      </div>
      <section className="profile-works" aria-labelledby="profile-works-title">
        <header className="profile-works-header">
          <h2 id="profile-works-title">作品</h2>
        </header>
        {error && <div className="profile-state">
          <WifiOff size={24} aria-hidden="true" /><p role="alert">{error}</p>
          <button className="secondary" type="button" onClick={onRetry}>重试</button>
        </div>}
        {works.length > 0 ? <ul className="profile-work-grid">
          {works.map((video) => <li key={video.id}><ProfileWork video={video} onPlay={onPlay} /></li>)}
        </ul> : pending ? <div className="profile-state" role="status"><p>正在加载个人主页…</p></div>
          : !error && <div className="profile-state">
            <Clapperboard size={27} strokeWidth={1.6} aria-hidden="true" /><p>还没有发布作品</p>
            <button className="primary" type="button" onClick={onPublish}><Plus size={17} />发布视频</button>
          </div>}
      </section>
    </div>
  </section>
}

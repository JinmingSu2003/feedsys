import { useEffect, useMemo, useState } from 'react'
import { Check, Clapperboard, Film, Grid3X3, Heart, Play, Plus, Settings2, UserRound, WifiOff } from 'lucide-react'
import { getProfile, mediaURL } from './api'
import { EmptyFeed, Feed } from './Feed'
import { VideoCover } from './VideoCover'

const formatCount = new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 })

function ProfileAvatar({ account }) {
  const [broken, setBroken] = useState('')
  const src = mediaURL(account.avatar_url)

  return <span className="avatar profile-avatar" aria-hidden="true">
    {src && src !== broken ? <img src={src} alt="" onError={() => setBroken(src)} />
      : Array.from(account.username || '用')[0]}
  </span>
}

function ProfileWork({ video, like, onPlay }) {
  const title = video.title || '未命名视频'

  return <button className="profile-work" type="button" disabled={!video.playURL}
    aria-label={video.playURL ? `播放 ${title}` : `${title}，暂时无法播放`} onClick={() => onPlay(video)}>
    <VideoCover video={video} className="profile-work-cover" fallback={<Film size={25} strokeWidth={1.5} />}>
      {video.playURL && <span className="profile-work-play"><Play size={15} fill="currentColor" /></span>}
      <span className="profile-work-likes"><Heart size={16} fill={like.liked ? 'var(--heart)' : 'none'} />
        {formatCount.format(like.count)}</span>
    </VideoCover>
    <span className="profile-work-title" title={title}>{title}</span>
  </button>
}

export function Profile({ session, authorID, videoID, feedProps, revision, deletedVideoIDs,
  onRetry, onSignIn, onManage, onPlay, onPublish, onSessionExpired, children }) {
  const [result, setResult] = useState({ data: null, pending: true, error: '' })
  const [popular, setPopular] = useState(false)
  const own = !authorID || authorID === session?.account_id
  const { data, pending, error } = result
  const works = useMemo(() => {
    const list = data?.videos.filter((video) => !deletedVideoIDs.has(video.id)) || []
    if (popular) list.sort((a, b) => b.count - a.count)
    return list
  }, [data, deletedVideoIDs, popular])

  useEffect(() => {
    if (!session && !authorID) return
    const controller = new AbortController()
    const { signal } = controller
    setResult((current) => ({ ...current, pending: true, error: '' }))

    async function load() {
      try {
        const data = await getProfile({ authorID, token: session?.token, signal })
        if (!signal.aborted) setResult({ data, pending: false, error: '' })
      } catch (error) {
        if (signal.aborted) return
        if (!authorID && error.status === 401) await onSessionExpired(session)
        const message = error.status === 404 ? '该作者不存在' : error.message
        if (!signal.aborted) setResult((current) => ({ ...current, pending: false, error: message }))
      }
    }

    load()
    return () => controller.abort()
  }, [authorID, session, revision, onSessionExpired])

  if (!session && !authorID) return <div className="watch-layout"><EmptyFeed icon={UserRound} title="登录后查看个人主页"
    action="登录" onAction={onSignIn} /></div>

  const account = data?.account || { id: authorID || session.account_id, username: own ? session.username : '' }
  const follow = !own && data && feedProps.getFollow(authorID)
  const cover = data?.videos.find((video) => !deletedVideoIDs.has(video.id) && video.coverURL)?.coverURL
  const initialIndex = videoID ? works.findIndex((video) => video.id === videoID) : -1
  const playing = initialIndex >= 0
  const workCount = data && data.video_count - (data.videos.length - works.length)
  // Start with all works, including those beyond the most recent 200.
  const likes = data && data.videos.reduce((sum, video) => {
    const current = deletedVideoIDs.has(video.id) ? 0 : feedProps.getLike(video).count
    return sum + current - video.count
  }, data.total_likes)
  const label = own ? '我的个人主页' : '作者主页'

  return <>
    <section className="profile-view" aria-label={label} inert={playing ? '' : undefined}>
      <div className="profile-content">
        <div className="profile-card">
          <div className="profile-cover" aria-hidden="true">
            {cover && <img key={cover} src={cover} alt="" decoding="async"
              onError={(event) => { event.currentTarget.hidden = true }} />}
          </div>
          <div className="profile-summary">
            <ProfileAvatar account={account} />
            <div className="profile-identity">
              <h2>{account.username || (pending ? '正在加载…' : label)}</h2>
              <p className="profile-id">影流号 {account.id}</p>
            </div>
            {own ? <button className="secondary profile-settings" type="button" onClick={onManage} aria-haspopup="dialog">
              <Settings2 size={17} aria-hidden="true" /><span>账号设置</span>
            </button> : follow && <button className={'profile-settings ' + (follow.followed ? 'secondary' : 'primary profile-follow')}
              type="button" disabled={follow.pending} aria-busy={follow.pending} onClick={() => feedProps.onFollow(authorID)}
              aria-label={follow.retry ? '重新加载关注状态' : (follow.followed ? '取消关注 ' : '关注 ') + account.username}>
              {follow.followed ? <Check size={17} /> : <Plus size={17} />}
              {follow.retry ? '重试' : follow.followed ? '已关注' : '关注'}
            </button>}
            {data && <p className="profile-bio">{account.bio?.trim() || '暂无简介'}</p>}
          </div>
          <dl className="profile-stats">
            <div><dt>获赞</dt><dd>{data ? formatCount.format(Math.max(0, likes)) : '—'}</dd></div>
            <div><dt>关注</dt><dd>{data ? formatCount.format(data.following_count) : '—'}</dd></div>
            <div><dt>粉丝</dt><dd>{data ? formatCount.format(data.follower_count) : '—'}</dd></div>
          </dl>
        </div>
        <section className="profile-works" aria-label="作品">
          <header className="profile-works-header">
            <h2><Grid3X3 size={17} />作品 {data && formatCount.format(workCount)}</h2>
            {works.length > 1 && <div className="profile-sort" role="group" aria-label="作品排序">
              <button type="button" aria-pressed={!popular} onClick={() => setPopular(false)}>最新</button>
              <button type="button" aria-pressed={popular} onClick={() => setPopular(true)}>最多赞</button>
            </div>}
          </header>
          {error && <div className="profile-state">
            <WifiOff size={24} aria-hidden="true" /><p role="alert">{error}</p>
            <button className="secondary" type="button" onClick={onRetry}>重试</button>
          </div>}
          {workCount > works.length && <p className="profile-id">展示最近发布的 {works.length} 个作品</p>}
          {works.length > 0 ? <ul className="profile-work-grid">
            {works.map((video) => <li key={video.id}>
              <ProfileWork video={video} like={feedProps.getLike(video)} onPlay={onPlay} />
            </li>)}
          </ul> : pending ? <div className="profile-state" role="status"><p>正在加载主页…</p></div>
            : !error && <div className="profile-state">
              <Clapperboard size={27} strokeWidth={1.6} aria-hidden="true" /><p>还没有发布作品</p>
              {own && <button className="primary" type="button" onClick={onPublish}><Plus size={17} />发布视频</button>}
            </div>}
        </section>
      </div>
    </section>
    {playing && <div className={'watch-layout' + (children ? ' has-comments' : '')}>
      <Feed {...feedProps} videos={works} initialIndex={initialIndex} />
      {children}
    </div>}
  </>
}

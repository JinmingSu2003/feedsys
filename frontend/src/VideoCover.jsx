import { useCallback, useEffect, useRef, useState } from 'react'

const frames = new Map()
const visibilityCallbacks = new WeakMap()
let coverObserver

function observeCover(element, callback) {
  coverObserver ??= new IntersectionObserver((entries) => {
    for (const entry of entries) visibilityCallbacks.get(entry.target)?.(entry.isIntersecting)
  })
  visibilityCallbacks.set(element, callback)
  coverObserver.observe(element)
  return () => {
    coverObserver.unobserve(element)
    visibilityCallbacks.delete(element)
  }
}

function captureFrame(video) {
  const scale = Math.min(1, 640 / Math.max(video.videoWidth, video.videoHeight))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(video.videoWidth * scale))
  canvas.height = Math.max(1, Math.round(video.videoHeight * scale))

  try {
    const context = canvas.getContext('2d')
    if (!context) return ''
    context.drawImage(video, 0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/jpeg', 0.82)
  } catch {
    // Some cross-origin videos can be displayed but cannot be read from a canvas.
    return ''
  }
}

function MidpointFrame({ src, onCapture, onUnavailable }) {
  const player = useRef(null)
  const timer = useRef(0)
  const [visible, setVisible] = useState(false)

  useEffect(() => {
    const element = player.current
    timer.current = window.setTimeout(onUnavailable, 12000)
    element.src = src
    return () => {
      window.clearTimeout(timer.current)
      element.removeAttribute('src')
      element.load()
    }
  }, [onUnavailable, src])

  function seekToMiddle(event) {
    const video = event.currentTarget
    if (!(Number.isFinite(video.duration) && video.duration > 0 && video.videoWidth > 0 && video.videoHeight > 0)) {
      onUnavailable()
      return
    }
    video.currentTime = video.duration / 2
  }

  function showFrame(event) {
    window.clearTimeout(timer.current)
    const image = captureFrame(event.currentTarget)
    if (image) onCapture(image)
    else setVisible(true)
  }

  return <video ref={player} className="cover-media" style={{ visibility: visible ? undefined : 'hidden' }}
    preload="metadata" muted playsInline
    onLoadedMetadata={seekToMiddle} onSeeked={showFrame} onError={onUnavailable} />
}

export function VideoCover({ video, className, fallback, children }) {
  const root = useRef(null)
  const [inView, setInView] = useState(false)
  const [brokenCovers, setBrokenCovers] = useState([])
  const [unavailableVideo, setUnavailableVideo] = useState('')
  const [captured, setCaptured] = useState(null)
  const src = video.playURL
  const provided = [video.coverURL, video.generatedCoverURL].find((url) => url && !brokenCovers.includes(url))
  const frame = captured?.src === src ? captured.image : frames.get(src)
  const image = provided || frame
  const needsFrame = !image && !!src && src !== unavailableVideo
  const markUnavailable = useCallback(() => setUnavailableVideo(src), [src])

  useEffect(() => {
    if (needsFrame) return observeCover(root.current, setInView)
  }, [needsFrame])

  function storeFrame(imageURL) {
    frames.set(src, imageURL)
    if (frames.size > 64) frames.delete(frames.keys().next().value)
    setCaptured({ src, image: imageURL })
  }

  return <span ref={root} className={className} aria-hidden="true">
    {fallback}
    {image ? <img className="cover-media" src={image} alt="" loading="lazy"
      onError={() => { if (provided) setBrokenCovers((urls) => [...urls, provided]) }} />
      : needsFrame && inView && <MidpointFrame key={src} src={src} onCapture={storeFrame}
        onUnavailable={markUnavailable} />}
    {children}
  </span>
}

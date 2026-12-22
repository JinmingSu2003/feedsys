import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ArrowLeft, ArrowUpLeft, Clock3, Search, Trash2, TrendingUp, X } from 'lucide-react'
import { searchVideos } from './api'

function readHistory(key) {
  try {
    const words = JSON.parse(localStorage.getItem(key))
    if (Array.isArray(words)) return words.filter((word) => typeof word === 'string' && word.trim()).slice(0, 8)
  } catch {
    // Searches still work when storage is unavailable.
  }
  return []
}

export function Highlight({ text, keyword }) {
  if (!keyword) return text
  const index = text.toLowerCase().indexOf(keyword.toLowerCase())
  if (index < 0) return text
  const end = index + keyword.length
  return <>{text.slice(0, index)}<mark>{text.slice(index, end)}</mark>{text.slice(end)}</>
}

export function SearchBar({ accountID, keyword, latest, onSearch }) {
  const historyKey = 'video-feed-search-' + (accountID ?? 'guest')
  const [history, setHistory] = useState(() => readHistory(historyKey))
  const [value, setValue] = useState(keyword)
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const [matches, setMatches] = useState(null)
  const input = useRef(null)
  const term = value.trim()

  useEffect(() => {
    setValue(keyword)
    setOpen(false)
  }, [keyword])

  useEffect(() => {
    if (!open || !term) return
    const controller = new AbortController()
    const timer = setTimeout(async () => {
      try {
        const { videos } = await searchVideos(term, { limit: 6, signal: controller.signal })
        if (!controller.signal.aborted) setMatches({ term, videos })
      } catch {
        // Keep local suggestions available. Explicit searches show errors and a retry button.
      }
    }, 300)
    return () => {
      clearTimeout(timer)
      controller.abort()
    }
  }, [open, term])

  function focus() {
    setOpen(true)
    setActive(-1)
    input.current.focus()
  }

  useLayoutEffect(() => {
    if (open) input.current.focus()
  }, [open])

  function dismiss() {
    setOpen(false)
    setActive(-1)
    setValue(keyword)
    input.current.blur()
  }

  useEffect(() => {
    function shortcut(event) {
      if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || event.isComposing ||
          event.target.closest?.('input, textarea, select, [contenteditable], dialog') || document.querySelector('dialog[open]')) return
      event.preventDefault()
      focus()
      input.current.select()
    }
    window.addEventListener('keydown', shortcut)
    return () => window.removeEventListener('keydown', shortcut)
  }, [])

  function saveHistory(words) {
    setHistory(words)
    try {
      if (words.length) localStorage.setItem(historyKey, JSON.stringify(words))
      else localStorage.removeItem(historyKey)
    } catch {
      // Keep history in memory for this session.
    }
  }

  function submit(word) {
    const query = word.trim()
    if (!query) return focus()
    saveHistory([query, ...history.filter((item) => item !== query)].slice(0, 8))
    setValue(query)
    setOpen(false)
    setActive(-1)
    input.current.blur()
    onSearch(query)
  }

  const includesTerm = (word) => word.toLowerCase().includes(term.toLowerCase())
  const recent = history.filter(includesTerm)
  const candidates = matches?.term === term ? matches.videos : latest
  const suggestions = [...new Set(candidates.flatMap((video) => [
    term && includesTerm(video.author) ? video.author : '',
    video.title,
  ]))].filter((word) => word && word !== term && !recent.includes(word) && includesTerm(word)).slice(0, 6)
  const choices = [...recent, ...suggestions]
  const expanded = open && choices.length > 0

  function handleKey(event) {
    if (event.nativeEvent.isComposing || event.keyCode === 229) return
    if (event.key === 'Escape') {
      event.preventDefault()
      event.stopPropagation()
      dismiss()
    } else if (expanded && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
      event.preventDefault()
      const next = event.key === 'ArrowDown' ? (active + 1) % choices.length : active <= 0 ? choices.length - 1 : active - 1
      setActive(next)
      document.getElementById('search-choice-' + next)?.scrollIntoView({ block: 'nearest' })
    }
  }

  return <form role="search" className={'video-search' + (open ? ' is-open' : '') + (keyword ? ' has-query' : '')}
    onSubmit={(event) => { event.preventDefault(); submit(choices[active] ?? term) }}
    onKeyDown={handleKey} onBlur={(event) => {
      if (!event.currentTarget.contains(event.relatedTarget)) {
        setOpen(false)
        setActive(-1)
      }
    }}>
    <button type="button" className="icon-button search-launch" aria-label="打开搜索" onClick={focus}><Search size={19} /></button>
    <button type="button" className="icon-button search-dismiss" aria-label="取消搜索" onClick={dismiss}><ArrowLeft size={20} /></button>
    <div className="search-box">
      <input ref={input} value={value} role="combobox" aria-label="搜索视频或作者" autoComplete="off" enterKeyHint="search"
        aria-expanded={expanded} aria-autocomplete="list" aria-controls={expanded ? 'search-choices' : undefined}
        aria-activedescendant={expanded && active >= 0 ? 'search-choice-' + active : undefined}
        placeholder="搜索视频或作者" onFocus={focus} onChange={(event) => {
          setValue(event.target.value)
          setActive(-1)
          setOpen(true)
        }} />
      {value && <button type="button" className="search-clear" aria-label="清空搜索框"
        onClick={() => { setValue(''); focus() }}><X size={13} strokeWidth={3} /></button>}
      <button className="search-submit" type="submit" aria-label="搜索"><Search size={19} strokeWidth={2.4} /><span>搜索</span></button>
    </div>
    {expanded && <div className="search-popover" onMouseDown={(event) => event.preventDefault()}>
      <div id="search-choices" role="listbox" aria-label="搜索建议">
        {recent.length > 0 && <div className="search-heading">
          <strong>搜索历史</strong>
          <button type="button" aria-label="清空搜索历史" onClick={() => { saveHistory([]); focus() }}><Trash2 size={14} />清空</button>
        </div>}
        {choices.map((word, index) => {
          const isHistory = index < recent.length
          return <div key={word}>
            {index === recent.length && <div className="search-heading"><strong>{term ? '相关搜索' : '最近发布'}</strong></div>}
            <div className={'search-choice' + (active === index ? ' active' : '')}>
              <button id={'search-choice-' + index} type="button" role="option" aria-selected={active === index}
                tabIndex={-1} onClick={() => submit(word)}>
                {isHistory ? <Clock3 size={16} /> : term ? <Search size={16} /> : <TrendingUp size={16} />}
                <span><Highlight text={word} keyword={term} /></span>
              </button>
              {isHistory ? <button type="button" aria-label={'删除搜索记录 ' + word} onClick={() => {
                saveHistory(history.filter((item) => item !== word))
                focus()
              }}><X size={15} /></button> : <button type="button" aria-label={'填入 ' + word} onClick={() => {
                setValue(word)
                focus()
              }}><ArrowUpLeft size={16} /></button>}
            </div>
          </div>
        })}
      </div>
    </div>}
  </form>
}

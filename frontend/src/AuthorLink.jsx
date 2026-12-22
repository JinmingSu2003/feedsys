export function AuthorLink({ id, name, onAuthor, children, className = '', tabIndex }) {
  if (!Number.isSafeInteger(id) || id <= 0) return <span className={className}>{children}</span>

  return <a className={'author-link ' + className} href={'/?author=' + id}
    tabIndex={tabIndex} aria-label={'查看 ' + name + ' 的主页'}
    onClick={(event) => {
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return
      event.preventDefault()
      onAuthor(id)
    }}>{children}</a>
}

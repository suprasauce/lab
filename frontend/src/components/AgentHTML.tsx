import { Children, useMemo, type ReactNode } from 'react'

// Rebuild only the server's supported presentation tags as React elements.
// No raw HTML, event handlers, URLs, or arbitrary attributes are mounted.
export default function AgentHTML({ html, disabled, onRun }: { html: string; disabled: boolean; onRun: () => void }) {
  const nodes = useMemo(() => {
    const document = new DOMParser().parseFromString(html, 'text/html')
    function render(node: Node): ReactNode {
      if (node.nodeType === Node.TEXT_NODE) return node.textContent
      if (!(node instanceof Element)) return null
      if (node.tagName === 'BUTTON') return node.getAttribute('data-action') === 'run-backtest'
        ? <button type="button" className="run-button" disabled={disabled} onClick={onRun}>{node.textContent || 'Run Backtest'}</button> : null
      const children = Children.toArray(Array.from(node.childNodes, render))
      if (node.tagName === 'PRE') return <pre className="agent-source">{children}</pre>
      if (node.tagName === 'CODE') return <code>{children}</code>
      return null
    }
    return Children.toArray(Array.from(document.body.childNodes, render))
  }, [html, disabled, onRun])
  return <div className="agent-html">{nodes}</div>
}

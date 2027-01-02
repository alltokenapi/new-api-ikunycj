import { useEffect, useState, type ReactNode } from 'react'
import { ApiError } from '../lib/api'

export function ErrorBanner({ error, onClose }: { error: string; onClose?: () => void }) {
  if (!error) return null
  return (
    <div className="alert error">
      <div className="row between">
        <span className="wrap grow">{error}</span>
        {onClose && (
          <button className="btn link small" onClick={onClose}>
            关闭
          </button>
        )}
      </div>
    </div>
  )
}

export function Notice({ kind = 'success', children }: { kind?: 'success' | 'info' | 'warn' | 'error'; children: ReactNode }) {
  return <div className={`alert ${kind}`}>{children}</div>
}

export function Badge({ tone = 'muted', children }: { tone?: string; children: ReactNode }) {
  return <span className={`badge ${tone}`}>{children}</span>
}

export function Loading() {
  return (
    <div className="empty">
      <span className="spinner" /> 加载中…
    </div>
  )
}

export function Empty({ children = '暂无数据' }: { children?: ReactNode }) {
  return <div className="empty">{children}</div>
}

export function Modal({
  title,
  onClose,
  children,
  footer,
  narrow,
}: {
  title: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  narrow?: boolean
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])
  return (
    <div className="modal-mask" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className={`modal ${narrow ? 'narrow' : ''}`}>
        <div className="modal-head">
          <h3>{title}</h3>
          <button className="btn link" onClick={onClose} aria-label="关闭">
            ✕
          </button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-foot">{footer}</div>}
      </div>
    </div>
  )
}

export function Pager({
  page,
  pageSize,
  total,
  onChange,
}: {
  page: number
  pageSize: number
  total: number
  onChange: (page: number) => void
}) {
  const pages = Math.max(1, Math.ceil(total / pageSize))
  return (
    <div className="pager">
      <span className="info">
        共 {total} 条 · 第 {page} / {pages} 页
      </span>
      <button className="btn small" disabled={page <= 1} onClick={() => onChange(page - 1)}>
        上一页
      </button>
      <button className="btn small" disabled={page >= pages} onClick={() => onChange(page + 1)}>
        下一页
      </button>
    </div>
  )
}

export function useAsyncAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const run = async (fn: () => Promise<void>) => {
    setBusy(true)
    setError('')
    try {
      await fn()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, setError, run }
}

export function Field({ label, hint, children, full }: { label: ReactNode; hint?: string; children: ReactNode; full?: boolean }) {
  return (
    <div className={`field ${full ? 'full' : ''}`}>
      <label>{label}</label>
      {children}
      {hint && <span className="hint">{hint}</span>}
    </div>
  )
}

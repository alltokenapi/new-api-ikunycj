import { useCallback, useEffect, useState } from 'react'
import { api } from '../lib/api'
import type { Page, SyncJob } from '../lib/types'
import { Badge, Empty, ErrorBanner, Loading, Pager } from '../components/ui'
import { SYNC_TYPE_LABEL, formatTime } from '../lib/format'
import { useAuth } from '../lib/auth'

const PAGE_SIZE = 20

const STATE_LABEL: Record<string, string> = {
  running: '运行中',
  succeeded: '成功',
  failed: '失败',
}

export default function Jobs() {
  const { user } = useAuth()
  const [items, setItems] = useState<SyncJob[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [type, setType] = useState('')
  const [state, setState] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const res = await api.get<Page<SyncJob>>('/sync-jobs', { p: page, page_size: PAGE_SIZE, type, state })
      setItems(res.items || [])
      setTotal(res.total || 0)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [page, type, state])

  useEffect(() => {
    void load()
  }, [load])

  return (
    <div className="card">
      <div className="row" style={{ marginBottom: 12 }}>
        <select
          value={type}
          onChange={(e) => {
            setPage(1)
            setType(e.target.value)
          }}
        >
          <option value="">全部类型</option>
          {Object.entries(SYNC_TYPE_LABEL).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </select>
        <select
          value={state}
          onChange={(e) => {
            setPage(1)
            setState(e.target.value)
          }}
        >
          <option value="">全部状态</option>
          {Object.entries(STATE_LABEL).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </select>
        <button className="btn small" onClick={() => void load()}>
          刷新
        </button>
        {user?.role !== 'super_admin' && <span className="small muted">渠道推送任务与重试请在「渠道」页查看</span>}
      </div>
      <ErrorBanner error={error} onClose={() => setError('')} />
      {loading ? (
        <Loading />
      ) : items.length === 0 ? (
        <Empty />
      ) : (
        <>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>ID</th>
                  <th>类型</th>
                  <th>触发</th>
                  <th>状态</th>
                  <th>摘要</th>
                  <th>错误</th>
                  <th>开始</th>
                  <th>结束</th>
                </tr>
              </thead>
              <tbody>
                {items.map((j) => (
                  <tr key={j.id}>
                    <td>{j.id}</td>
                    <td>{SYNC_TYPE_LABEL[j.type] || j.type}</td>
                    <td>{j.trigger}</td>
                    <td>
                      <Badge tone={j.state === 'succeeded' ? 'success' : j.state === 'failed' ? 'danger' : 'info'}>
                        {STATE_LABEL[j.state] || j.state}
                      </Badge>
                    </td>
                    <td className="small mono wrap" style={{ maxWidth: 260 }}>
                      {j.summary || '-'}
                    </td>
                    <td className="small wrap" style={{ color: 'var(--danger)', maxWidth: 260 }}>
                      {j.error}
                    </td>
                    <td className="small">{formatTime(j.started_at || j.created_at)}</td>
                    <td className="small">{j.finished_at ? formatTime(j.finished_at) : '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pager page={page} pageSize={PAGE_SIZE} total={total} onChange={setPage} />
        </>
      )}
    </div>
  )
}

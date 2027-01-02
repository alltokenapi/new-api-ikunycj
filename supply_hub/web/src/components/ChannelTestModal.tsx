import { useState } from 'react'
import { api } from '../lib/api'
import type { Channel, TestResultView } from '../lib/types'
import { Badge, ErrorBanner, Modal, Notice } from './ui'
import { useAuth } from '../lib/auth'

interface RowState {
  running: boolean
  result?: TestResultView
  error?: string
}

function splitModels(csv: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const raw of (csv || '').split(',')) {
    const m = raw.trim()
    if (!m || seen.has(m)) continue
    seen.add(m)
    out.push(m)
  }
  return out
}

// ChannelTestModal：按模型逐个测试。任一行测试通过后，渠道即可提交主站。
export function ChannelTestModal({
  channel,
  onClose,
  onChanged,
}: {
  channel: Channel
  onClose: () => void
  onChanged: () => Promise<void>
}) {
  const [ch, setCh] = useState<Channel>(channel)
  const { user } = useAuth()
  const isAdmin = user?.role === 'super_admin'
  const [rows, setRows] = useState<Record<string, RowState>>({})
  const [error, setError] = useState('')

  const models = splitModels(ch.models)
  const testModel = (ch.test_model || '').trim()
  // 支持的模型 + 测试模型（test_model 可能不在 models 里），去重后每行一个。
  if (testModel && !models.includes(testModel)) models.push(testModel)
  // 渠道未填写模型时仍允许按默认规则测一次（test_model / gpt-4o-mini 兜底）。
  const list = models.length > 0 ? models : ['']

  const runRow = async (model: string) => {
    const key = model || '__default__'
    setError('')
    setRows((r) => ({ ...r, [key]: { running: true, result: r[key]?.result, error: undefined } }))
    try {
      const res = await api.post<TestResultView>(`/channels/${ch.id}/test`, model ? { model } : {})
      setRows((r) => ({ ...r, [key]: { running: false, result: res } }))
      if (res.channel) setCh(res.channel)
      await onChanged()
    } catch (e) {
      setRows((r) => ({ ...r, [key]: { running: false, result: r[key]?.result, error: (e as Error).message } }))
    }
  }

  const runAll = async () => {
    for (const model of list) {
      // 顺序执行，避免对上游造成瞬时并发压力
      // eslint-disable-next-line no-await-in-loop
      await runRow(model)
    }
  }

  const anyRunning = Object.values(rows).some((r) => r.running)
  const passed = ch.last_test_ok

  return (
    <Modal
      title={`测试连通性：${ch.name}`}
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose}>
            关闭
          </button>
          <button className="btn" disabled={anyRunning} onClick={() => void runAll()}>
            {anyRunning ? '测试中…' : '全部测试'}
          </button>
        </>
      }
    >
      <ErrorBanner error={error} onClose={() => setError('')} />
      {passed ? (
        <Notice kind="success">
          {isAdmin ? '已有模型测试通过，可以关闭此窗口并提交主站。' : '已有模型测试通过，可以关闭此窗口，等待管理员提交主站。'}
        </Notice>
      ) : (
        <Notice kind="info">
          {isAdmin ? '逐行点击「测试」；只要任意一个模型测试通过，即可提交主站。' : '逐行点击「测试」；只要任意一个模型测试通过，即可等待管理员提交主站。'}
        </Notice>
      )}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>模型</th>
              <th>结果</th>
              <th>路径 / HTTP</th>
              <th>耗时</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {list.map((model) => {
              const key = model || '__default__'
              const st = rows[key]
              const res = st?.result
              const ok = !!res?.ok
              return (
                <tr key={key}>
                  <td className="mono small">
                    {model || '（默认：test_model / 模型列表第一个）'}
                    {model && model === testModel && <span className="small muted">（测试模型）</span>}
                  </td>
                  <td style={{ maxWidth: 280 }}>
                    {st?.running ? (
                      <span className="small muted">测试中…</span>
                    ) : st?.error ? (
                      <span className="small wrap" style={{ color: 'var(--danger)' }}>
                        {st.error}
                      </span>
                    ) : res ? (
                      <>
                        {ok ? <Badge tone="success">通过</Badge> : <Badge tone="danger">失败</Badge>}
                        {!ok && res.error && (
                          <div className="small wrap" style={{ color: 'var(--danger)' }}>
                            {res.error}
                          </div>
                        )}
                      </>
                    ) : (
                      <span className="small muted">未测试</span>
                    )}
                  </td>
                  <td className="mono small">
                    {res ? (
                      <>
                        {res.request_path}
                        <div className="muted">HTTP {res.http_status}</div>
                      </>
                    ) : (
                      '-'
                    )}
                  </td>
                  <td className="small">{res ? `${res.response_time_ms}ms` : '-'}</td>
                  <td>
                    <button
                      className="btn small"
                      disabled={!!st?.running || anyRunning || ch.status === 'disabled'}
                      onClick={() => void runRow(model)}
                    >
                      {st?.running ? '…' : '测试'}
                    </button>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </Modal>
  )
}

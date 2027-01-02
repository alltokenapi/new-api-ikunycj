import { useCallback, useEffect, useState } from 'react'
import { api } from '../lib/api'
import type { Channel, ChannelTest, Page, PushJob, User } from '../lib/types'
import { useAuth } from '../lib/auth'
import { Badge, Empty, ErrorBanner, Loading, Modal, Notice, Pager } from '../components/ui'
import {
  ACTION_LABEL,
  CHANNEL_STATUS_LABEL,
  CHANNEL_STATUS_TONE,
  JOB_STATE_LABEL,
  formatTime,
} from '../lib/format'
import { channelTypeLabel } from '../lib/channelTypes'
import { ChannelFormModal } from '../components/ChannelFormModal'
import { ChannelTestModal } from '../components/ChannelTestModal'

const PAGE_SIZE = 20

export default function Channels() {
  const { user } = useAuth()
  const isAdmin = user?.role === 'super_admin'
  const [items, setItems] = useState<Channel[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [status, setStatus] = useState('')
  const [keyword, setKeyword] = useState('')
  const [ownerId, setOwnerId] = useState('')
  const [owners, setOwners] = useState<User[]>([])
  const [editing, setEditing] = useState<Channel | 'new' | null>(null)
  const [detail, setDetail] = useState<Channel | null>(null)
  const [testing, setTesting] = useState<Channel | null>(null)
  const [busyId, setBusyId] = useState<number | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const res = await api.get<Page<Channel>>('/channels', {
        p: page,
        page_size: PAGE_SIZE,
        status,
        keyword,
        owner_id: user?.role === 'super_admin' ? ownerId : undefined,
      })
      setItems(res.items || [])
      setTotal(res.total || 0)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [page, status, keyword, ownerId, user?.role])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    if (user?.role !== 'super_admin') return
    api
      .get<Page<User>>('/suppliers')
      .then((r) => setOwners((r.items || []).filter((u) => u.role !== 'super_admin')))
      .catch(() => undefined)
  }, [user?.role])

  // 有任务进行中时自动刷新列表
  const hasPending = items.some((c) => c.status === 'pushing' || c.status === 'testing')
  useEffect(() => {
    if (!hasPending) return
    const t = setInterval(() => void load(), 2500)
    return () => clearInterval(t)
  }, [hasPending, load])

  const openTest = (ch: Channel) => {
    setError('')
    setNotice('')
    setTesting(ch)
  }

  const runPush = async (ch: Channel) => {
    if (!ch.test_supported && !ch.last_test_ok) {
      if (!confirm('该渠道类型不支持自动连通性测试，确认已人工核验可用并提交到主站？')) return
    }
    setBusyId(ch.id)
    setError('')
    setNotice('')
    try {
      const res = await api.post<{ job_id: number; action: string }>(`/channels/${ch.id}/push`, {
        human_confirmed: !ch.last_test_ok,
      })
      setNotice(`「${ch.name}」已提交主站任务 #${res.job_id}（${ACTION_LABEL[res.action] || res.action}），稍候自动执行`)
      await load()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusyId(null)
    }
  }

  const toggleStatus = async (ch: Channel) => {
    const target = ch.status === 'active' ? 2 : 1
    if (target === 2 && !confirm(`确定停用「${ch.name}」吗？主站渠道将同步停用。`)) return
    setBusyId(ch.id)
    setError('')
    try {
      await api.post(`/channels/${ch.id}/status`, { status: target })
      setNotice(`「${ch.name}」${target === 1 ? '启用' : '停用'}任务已提交`)
      await load()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusyId(null)
    }
  }

  const remove = async (ch: Channel) => {
    const msg =
      ch.remote_channel_id > 0
        ? `「${ch.name}」已推送主站（主站 ID ${ch.remote_channel_id}）。\n删除会先同步删除主站渠道，成功后再删除本地记录。确认删除？`
        : `确定删除「${ch.name}」吗？`
    if (!confirm(msg)) return
    setBusyId(ch.id)
    setError('')
    setNotice('')
    try {
      const res = await api.del<{ pending_delete?: boolean; job_id?: number } | null>(`/channels/${ch.id}`)
      if (res && res.pending_delete) {
        setNotice(`「${ch.name}」删除任务 #${res.job_id} 已提交，主站删除成功后本地记录将被移除`)
      } else {
        setNotice(`「${ch.name}」已删除`)
      }
      await load()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusyId(null)
    }
  }

  const canCreate = true

  return (
    <>
      {editing && (
        <ChannelFormModal
          channel={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={async (saved, count) => {
            setEditing(null)
            if (count && count > 1) {
              setNotice(`已批量创建 ${count} 个渠道（首个：${saved.name}）`)
            } else {
              setNotice(`渠道「${saved.name}」已保存`)
            }
            await load()
          }}
        />
      )}
      {detail && <ChannelDetailModal channelId={detail.id} onClose={() => setDetail(null)} onChanged={load} />}
      {testing && (
        <ChannelTestModal
          channel={testing}
          onClose={() => {
            setTesting(null)
            void load()
          }}
          onChanged={load}
        />
      )}
      <div className="card">
        <div className="row between" style={{ marginBottom: 12 }}>
          <div className="row">
            <select
              value={status}
              onChange={(e) => {
                setPage(1)
                setStatus(e.target.value)
              }}
            >
              <option value="">全部状态</option>
              {Object.entries(CHANNEL_STATUS_LABEL).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
            {user?.role === 'super_admin' && (
              <select
                value={ownerId}
                onChange={(e) => {
                  setPage(1)
                  setOwnerId(e.target.value)
                }}
              >
                <option value="">全部归属</option>
                {owners.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.display_name || o.username} ({o.username})
                  </option>
                ))}
              </select>
            )}
            <input
              type="text"
              placeholder="搜索渠道名"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  setPage(1)
                  void load()
                }
              }}
            />
            <button
              className="btn"
              onClick={() => {
                setPage(1)
                void load()
              }}
            >
              查询
            </button>
          </div>
          {canCreate && (
            <button className="btn primary" onClick={() => setEditing('new')}>
              新建渠道
            </button>
          )}
        </div>
        <Notice kind="info">
          {isAdmin
            ? '流程：新建渠道（支持单 key / 每行一个 key 批量创建 / 多 key 合并为一个渠道，字段随渠道类型变化，与主站创建规则一致）→ 测试连通性 → 通过后提交主站（无需人工审核，推送成功即生效）→ 定时拉取用量。修改 key 或影响连通的字段后需重新测试才能再次同步。'
            : '流程：新建渠道（支持单 key / 每行一个 key 批量创建 / 多 key 合并为一个渠道）→ 测试连通性 → 测试通过后由管理员提交主站 → 定时拉取用量。修改 key 或影响连通的字段后需重新测试。'}
        </Notice>
        {notice && (
          <div className="alert success">
            <div className="row between">
              <span className="wrap grow">{notice}</span>
              <button className="btn link small" onClick={() => setNotice('')}>
                关闭
              </button>
            </div>
          </div>
        )}
        <ErrorBanner error={error} onClose={() => setError('')} />
        {loading && items.length === 0 ? (
          <Loading />
        ) : items.length === 0 ? (
          <Empty>暂无渠道，点击右上角「新建渠道」开始</Empty>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>ID</th>
                  <th>名称</th>
                  <th>归属</th>
                  <th>类型</th>
                  <th>状态</th>
                  <th>最近测试</th>
                  <th>主站</th>
                  <th>key</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {items.map((ch) => {
                  const tested = ch.last_test_ok
                  const busy = busyId === ch.id
                  const canPush = ch.test_supported ? tested : true
                  const pushDisabled = busy || !canPush || ch.status === 'disabled' || ch.status === 'testing' || ch.status === 'pushing'
                  const pushLabel = ch.remote_channel_id > 0 ? '同步更新' : '提交主站'
                  return (
                    <tr key={ch.id}>
                      <td>{ch.id}</td>
                      <td>
                        <button className="btn link" onClick={() => setDetail(ch)} style={{ padding: 0 }}>
                          {ch.name}
                        </button>
                        <div className="small muted truncate" style={{ maxWidth: 220 }} title={ch.base_url}>
                          {ch.base_url || '(默认地址)'}
                        </div>
                      </td>
                      <td>{ch.owner_name || `#${ch.owner_id}`}</td>
                      <td>{channelTypeLabel(ch.type)}</td>
                      <td>
                        <Badge tone={CHANNEL_STATUS_TONE[ch.status] || 'muted'}>{CHANNEL_STATUS_LABEL[ch.status] || ch.status}</Badge>
                      </td>
                      <td>
                        {ch.last_test_at ? (
                          <>
                            {ch.last_test_ok ? <Badge tone="success">通过</Badge> : <Badge tone="danger">失败</Badge>}{' '}
                            <span className="small muted">{ch.response_time_ms}ms</span>
                            {!ch.last_test_ok && ch.last_test_error && (
                              <div className="small" style={{ color: 'var(--danger)', maxWidth: 240 }}>
                                <div className="truncate" title={ch.last_test_error}>
                                  {ch.last_test_error}
                                </div>
                              </div>
                            )}
                          </>
                        ) : (
                          <span className="small muted">未测试</span>
                        )}
                        {!ch.test_supported && <div className="small muted">不支持自动测试</div>}
                      </td>
                      <td>
                        {ch.remote_channel_id > 0 ? (
                          <span className="mono small">#{ch.remote_channel_id}</span>
                        ) : (
                          <span className="small muted">未推送</span>
                        )}
                        {ch.remote_sync_error && (
                          <div className="small" style={{ color: 'var(--danger)', maxWidth: 200 }}>
                            <div className="truncate" title={ch.remote_sync_error}>
                              {ch.remote_sync_error}
                            </div>
                          </div>
                        )}
                      </td>
                      <td className="mono small">
                        ••••{ch.key_hint}
                        {ch.is_multi_key && <div className="small muted">多 key × {ch.multi_key_size}</div>}
                      </td>
                      <td className="actions">
                        {ch.test_supported && (
                          <button className="btn small" disabled={busy || ch.status === 'disabled' || ch.status === 'testing'} onClick={() => openTest(ch)}>
                            测试
                          </button>
                        )}{' '}
                        {isAdmin && (
                          <>
                            <button
                              className="btn small primary"
                              disabled={pushDisabled}
                              title={!canPush ? '请先测试连通性（任一模型通过即可）' : ch.test_supported ? '' : '不支持自动测试，提交时需人工确认'}
                              onClick={() => void runPush(ch)}
                            >
                              {pushLabel}
                            </button>{' '}
                          </>
                        )}
                        {ch.remote_channel_id > 0 && (
                          <>
                            {ch.status === 'active' ? (
                              <button className="btn small" disabled={busy} onClick={() => void toggleStatus(ch)}>
                                停用
                              </button>
                            ) : ch.status === 'disabled' ? (
                              <button className="btn small" disabled={busy} onClick={() => void toggleStatus(ch)}>
                                启用
                              </button>
                            ) : null}{' '}
                          </>
                        )}
                        <button className="btn small" onClick={() => setEditing(ch)}>
                          编辑
                        </button>{' '}
                        <button className="btn small danger" disabled={busy} onClick={() => void remove(ch)}>
                          删除
                        </button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <Pager page={page} pageSize={PAGE_SIZE} total={total} onChange={setPage} />
      </div>
    </>
  )
}

function ChannelDetailModal({
  channelId,
  onClose,
  onChanged,
}: {
  channelId: number
  onClose: () => void
  onChanged: () => Promise<void>
}) {
  const [ch, setCh] = useState<Channel | null>(null)
  const [tests, setTests] = useState<ChannelTest[]>([])
  const [jobs, setJobs] = useState<PushJob[]>([])
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [loading, setLoading] = useState(true)
  const { user: detailUser } = useAuth()
  const isAdmin = detailUser?.role === 'super_admin'

  const load = useCallback(async () => {
    setError('')
    try {
      const [c, t, j] = await Promise.all([
        api.get<Channel>(`/channels/${channelId}`),
        api.get<{ items: ChannelTest[] }>(`/channels/${channelId}/tests`),
        api.get<{ items: PushJob[] }>(`/channels/${channelId}/push-jobs`),
      ])
      setCh(c)
      setTests(t.items || [])
      setJobs(j.items || [])
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [channelId])

  useEffect(() => {
    void load()
  }, [load])

  const retry = async (job: PushJob) => {
    setError('')
    setNotice('')
    try {
      await api.post(`/push-jobs/${job.id}/retry`)
      setNotice(`任务 #${job.id} 已重新入队，稍候自动执行`)
      await load()
      await onChanged()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  return (
    <Modal
      title={ch ? `渠道详情：${ch.name}` : '渠道详情'}
      onClose={onClose}
      footer={
        <button className="btn" onClick={onClose}>
          关闭
        </button>
      }
    >
      <ErrorBanner error={error} onClose={() => setError('')} />
      {notice && <Notice kind="success">{notice}</Notice>}
      {loading ? (
        <Loading />
      ) : ch ? (
        <>
          <table style={{ marginBottom: 14 }}>
            <tbody>
              <tr>
                <th style={{ width: 120 }}>状态</th>
                <td>
                  <Badge tone={CHANNEL_STATUS_TONE[ch.status] || 'muted'}>{CHANNEL_STATUS_LABEL[ch.status] || ch.status}</Badge>
                </td>
              </tr>
              <tr>
                <th>类型 / Base URL</th>
                <td>
                  {channelTypeLabel(ch.type)} · <span className="mono">{ch.base_url || '(默认)'}</span>
                </td>
              </tr>
              <tr>
                <th>Key</th>
                <td className="mono">
                  ••••{ch.key_hint}{' '}
                  <span className="muted small">
                    （v{ch.key_version}，仅显示尾号
                    {ch.is_multi_key ? `；多 key，共 ${ch.multi_key_size} 个，策略 ${ch.multi_key_strategy || 'random'}` : ''}）
                  </span>
                </td>
              </tr>
              {ch.openai_organization && (
                <tr>
                  <th>OpenAI Org</th>
                  <td className="mono">{ch.openai_organization}</td>
                </tr>
              )}
              <tr>
                <th>分组 / 权重 / 优先级</th>
                <td>
                  {ch.group || '-'} · {ch.weight} · {ch.priority}
                </td>
              </tr>
              {ch.other && (
                <tr>
                  <th>附加配置 other</th>
                  <td className="mono wrap small">{ch.other}</td>
                </tr>
              )}
              {ch.tag && (
                <tr>
                  <th>标签</th>
                  <td>{ch.tag}</td>
                </tr>
              )}
              {ch.remark && (
                <tr>
                  <th>备注</th>
                  <td className="wrap">{ch.remark}</td>
                </tr>
              )}
              {ch.model_mapping && (
                <tr>
                  <th>模型重定向</th>
                  <td className="mono wrap small">{ch.model_mapping}</td>
                </tr>
              )}
              {ch.status_code_mapping && (
                <tr>
                  <th>状态码映射</th>
                  <td className="mono wrap small">{ch.status_code_mapping}</td>
                </tr>
              )}
              {ch.settings && ch.settings !== '{}' && (
                <tr>
                  <th>settings</th>
                  <td className="mono wrap small">{ch.settings}</td>
                </tr>
              )}
              <tr>
                <th>模型</th>
                <td className="wrap">{ch.models || '-'}</td>
              </tr>
              <tr>
                <th>主站渠道</th>
                <td>
                  {ch.remote_channel_id > 0 ? `#${ch.remote_channel_id}` : '未推送'}
                  {ch.remote_synced_at ? <span className="muted small"> · 同步于 {formatTime(ch.remote_synced_at)}</span> : null}
                  {ch.remote_sync_error && <div style={{ color: 'var(--danger)' }} className="wrap small">{ch.remote_sync_error}</div>}
                </td>
              </tr>
            </tbody>
          </table>
          <div className="tabs">推送任务</div>
          {jobs.length === 0 ? (
            <Empty>暂无推送任务</Empty>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>动作</th>
                    <th>状态</th>
                    <th>尝试</th>
                    <th>下次重试</th>
                    <th>错误 / 时间</th>
                    <th></th>
                  </tr>
                </thead>
                <tbody>
                  {jobs.map((j) => (
                    <tr key={j.id}>
                      <td>{j.id}</td>
                      <td>{ACTION_LABEL[j.action] || j.action}</td>
                      <td>
                        <Badge tone={j.state === 'succeeded' ? 'success' : j.state === 'failed' ? 'danger' : j.state === 'pending' ? 'info' : 'muted'}>
                          {JOB_STATE_LABEL[j.state] || j.state}
                        </Badge>
                      </td>
                      <td>{j.attempts}</td>
                      <td className="small muted">{j.state === 'pending' && j.next_retry_at ? formatTime(j.next_retry_at) : '-'}</td>
                      <td className="small" style={{ maxWidth: 260 }}>
                        {j.last_error && (
                          <div className="wrap" style={{ color: 'var(--danger)' }}>
                            {j.last_error}
                          </div>
                        )}
                        <span className="muted">创建 {formatTime(j.created_at)}</span>
                        {j.finished_at ? <span className="muted"> · 结束 {formatTime(j.finished_at)}</span> : null}
                      </td>
                      <td>
                        {j.state === 'failed' && isAdmin && (
                          <button className="btn small" onClick={() => void retry(j)}>
                            重试
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <div className="tabs mt16">测试历史</div>
          {tests.length === 0 ? (
            <Empty>暂无测试记录</Empty>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>结果</th>
                    <th>模型</th>
                    <th>路径</th>
                    <th>HTTP</th>
                    <th>耗时</th>
                    <th>错误</th>
                  </tr>
                </thead>
                <tbody>
                  {tests.map((t) => (
                    <tr key={t.id}>
                      <td className="small muted">{formatTime(t.created_at)}</td>
                      <td>{t.ok ? <Badge tone="success">通过</Badge> : <Badge tone="danger">失败</Badge>}</td>
                      <td className="mono small">{t.model}</td>
                      <td className="mono small">{t.request_path}</td>
                      <td>{t.http_status}</td>
                      <td>{t.response_time_ms}ms</td>
                      <td className="small wrap" style={{ color: 'var(--danger)', maxWidth: 240 }}>
                        {t.error}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      ) : null}
    </Modal>
  )
}

import { useCallback, useEffect, useState } from 'react'
import { api } from '../lib/api'
import type { Channel, DeltaRow, Page, SummaryResult, UsageIssue } from '../lib/types'
import { useAuth } from '../lib/auth'
import { Badge, Empty, ErrorBanner, Loading, Notice, Pager } from '../components/ui'
import { ISSUE_KIND_LABEL, daysAgoUTC, formatNumber, formatTime, todayUTC } from '../lib/format'

const GROUP_OPTIONS = [
  { value: 'day', label: '按日' },
  { value: 'channel', label: '按渠道' },
  { value: 'supplier', label: '按供应商' },
]

const PAGE_SIZE = 20

export default function Bills() {
  const { user } = useAuth()
  const isSuper = user?.role === 'super_admin'
  const isL1 = user?.role === 'supplier_l1'
  const [tab, setTab] = useState<'summary' | 'deltas' | 'issues'>('summary')

  // 汇总
  const [from, setFrom] = useState(daysAgoUTC(6))
  const [to, setTo] = useState(todayUTC())
  const [groupBy, setGroupBy] = useState('day')
  const [scope, setScope] = useState<'tree' | 'self'>('tree')
  const [channelId, setChannelId] = useState('')
  const [summary, setSummary] = useState<SummaryResult | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [pulling, setPulling] = useState(false)
  const [channels, setChannels] = useState<Channel[]>([])

  // 增量流水
  const [deltas, setDeltas] = useState<DeltaRow[]>([])
  const [deltaTotal, setDeltaTotal] = useState(0)
  const [deltaPage, setDeltaPage] = useState(1)
  const [deltaChannelId, setDeltaChannelId] = useState('')
  const [deltaLoading, setDeltaLoading] = useState(false)

  // 异常
  const [issueState, setIssueState] = useState('open')
  const [issues, setIssues] = useState<UsageIssue[]>([])
  const [issueTotal, setIssueTotal] = useState(0)
  const [issuePage, setIssuePage] = useState(1)
  const [issueLoading, setIssueLoading] = useState(false)

  const loadSummary = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const res = await api.get<SummaryResult>('/usage/summary', {
        from,
        to,
        group_by: groupBy,
        scope: isL1 || isSuper ? scope : undefined,
        channel_id: channelId,
      })
      setSummary(res)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [from, to, groupBy, scope, channelId, isL1, isSuper])

  const loadDeltas = useCallback(async () => {
    setDeltaLoading(true)
    setError('')
    try {
      const res = await api.get<Page<DeltaRow>>('/usage/deltas', {
        p: deltaPage,
        page_size: PAGE_SIZE,
        channel_id: deltaChannelId,
        from,
        to,
      })
      setDeltas(res.items || [])
      setDeltaTotal(res.total || 0)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setDeltaLoading(false)
    }
  }, [deltaPage, deltaChannelId, from, to])

  const loadIssues = useCallback(async () => {
    setIssueLoading(true)
    setError('')
    try {
      const res = await api.get<Page<UsageIssue>>('/usage/issues', { state: issueState, p: issuePage, page_size: PAGE_SIZE })
      setIssues(res.items || [])
      setIssueTotal(res.total || 0)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setIssueLoading(false)
    }
  }, [issueState, issuePage])

  useEffect(() => {
    api
      .get<Page<Channel>>('/channels', { page_size: 100 })
      .then((r) => setChannels(r.items || []))
      .catch(() => undefined)
  }, [])

  useEffect(() => {
    if (tab === 'summary') void loadSummary()
  }, [tab, loadSummary])
  useEffect(() => {
    if (tab === 'deltas') void loadDeltas()
  }, [tab, loadDeltas])
  useEffect(() => {
    if (tab === 'issues') void loadIssues()
  }, [tab, loadIssues])

  const channelName = (id: number) => channels.find((c) => c.id === id)?.name || `#${id}`

  const reloadCurrent = useCallback(async () => {
    if (tab === 'summary') await loadSummary()
    else if (tab === 'deltas') await loadDeltas()
    else await loadIssues()
  }, [tab, loadSummary, loadDeltas, loadIssues])

  // refreshNow 只重新读取本地已入库的数据（不打主站）。
  const refreshNow = async () => {
    setError('')
    await reloadCurrent()
  }

  // pullNow 直接调用主站拉取渠道 used_quota 并抄表入账，随后刷新当前视图。
  const pullNow = async () => {
    setPulling(true)
    setError('')
    setNotice('')
    try {
      const res = await api.post<{ checked: number; updated: number; deltas: number; issues: number; baseline: number; failed: number }>('/usage/pull')
      let msg = `已从主站拉取：检查 ${res.checked} 个渠道，更新 ${res.updated} 个，新增增量 ${res.deltas} 条，新基线 ${res.baseline} 个，异常 ${res.issues} 个，失败 ${res.failed} 个`
      if (res.checked === 0) msg = '已连接主站，但当前没有「已生效」的渠道可拉取'
      if (res.failed > 0) msg += '（部分渠道拉取失败，请稍后重试或查看任务页）'
      setNotice(msg)
      await reloadCurrent()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setPulling(false)
    }
  }

  const resolveIssue = async (id: number) => {
    if (!confirm('确认已处理该异常？标记为已处理后将不再出现在 open 列表。')) return
    try {
      await api.post(`/usage/issues/${id}/resolve`)
      await loadIssues()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  return (
    <>
      <div className="card">
        <div className="row between">
          <div className="row">
            <button className={`btn ${tab === 'summary' ? 'primary' : ''}`} onClick={() => setTab('summary')}>
              用量汇总
            </button>
            <button className={`btn ${tab === 'deltas' ? 'primary' : ''}`} onClick={() => setTab('deltas')}>
              增量流水
            </button>
            <button className={`btn ${tab === 'issues' ? 'primary' : ''}`} onClick={() => setTab('issues')}>
              异常记录
            </button>
          </div>
          <div className="row">
            <button className="btn" onClick={() => void refreshNow()}>
              刷新
            </button>
            <button className="btn primary" disabled={pulling} onClick={() => void pullNow()} title="调用主站接口拉取当前可见渠道的 used_quota 并抄表入账">
              {pulling ? '拉取中…' : '从主站拉取'}
            </button>
          </div>
        </div>
      </div>

      <Notice kind="info">
        {user?.role === 'super_admin'
          ? '账单数据隔离：当前为超级管理员，可查看全部供应商渠道的账单。'
          : user?.role === 'supplier_l1'
            ? '账单数据隔离：仅可查看您自己及下属二级供应商渠道的账单，其他供应商的渠道账单不可见。'
            : '账单数据隔离：仅可查看您自己渠道的账单，其他供应商的渠道账单不可见。'}
      </Notice>

      <div className="card">
        <div className="row" style={{ marginBottom: 4 }}>
          <span className="muted small">日期（UTC）</span>
          <input type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
          <span className="muted">至</span>
          <input type="date" value={to} onChange={(e) => setTo(e.target.value)} />
          <button
            className="btn small"
            onClick={() => {
              setFrom(daysAgoUTC(6))
              setTo(todayUTC())
            }}
          >
            近 7 天
          </button>
          <button
            className="btn small"
            onClick={() => {
              setFrom(todayUTC())
              setTo(todayUTC())
            }}
          >
            今天
          </button>
          <span className="muted small" style={{ marginLeft: 8 }}>
            渠道
          </span>
          <select value={tab === 'deltas' ? deltaChannelId : channelId} onChange={(e) => {
            if (tab === 'deltas') {
              setDeltaChannelId(e.target.value)
              setDeltaPage(1)
            } else {
              setChannelId(e.target.value)
            }
          }}>
            <option value="">全部渠道</option>
            {channels.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </div>
      </div>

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

      {tab === 'summary' && (
        <div className="card">
          <div className="row between" style={{ marginBottom: 12 }}>
            <div className="row">
              {GROUP_OPTIONS.map((g) => (
                <button key={g.value} className={`btn small ${groupBy === g.value ? 'primary' : ''}`} onClick={() => setGroupBy(g.value)}>
                  {g.label}
                </button>
              ))}
            </div>
            {(isL1 || isSuper) && (
              <label className="checkbox">
                <input type="checkbox" checked={scope === 'self'} onChange={(e) => setScope(e.target.checked ? 'self' : 'tree')} />
                仅自身（不包含下属）
              </label>
            )}
          </div>
          {loading ? (
            <Loading />
          ) : summary ? (
            <>
              <div className="grid-cards">
                <div className="card stat" style={{ marginBottom: 0 }}>
                  <div className="label">区间合计金额（USD）</div>
                  <div className="value">${summary.usd}</div>
                  <div className="sub">{formatNumber(summary.delta_units)} quota 单位</div>
                </div>
                <div className="card stat" style={{ marginBottom: 0 }}>
                  <div className="label">区间</div>
                  <div className="value" style={{ fontSize: 16 }}>
                    {summary.from || '不限'} ~ {summary.to || '不限'}
                  </div>
                  <div className="sub">
                    范围：{user?.role === 'supplier_l2' ? '仅自身' : scope === 'self' ? '仅自身' : '含下属'} · 分组：{GROUP_OPTIONS.find((g) => g.value === summary.group_by)?.label}
                  </div>
                </div>
              </div>
              {summary.items.length === 0 ? (
                <Empty>该区间暂无用量数据（首次拉取只建立基线，之后按增量入账）</Empty>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>{summary.group_by === 'day' ? '日期（UTC）' : summary.group_by === 'channel' ? '渠道' : '供应商'}</th>
                        <th>增量单位</th>
                        <th>金额（USD）</th>
                        <th>读数次数</th>
                      </tr>
                    </thead>
                    <tbody>
                      {summary.items.map((it) => (
                        <tr key={it.key}>
                          <td>{it.label || it.key}</td>
                          <td>{formatNumber(it.delta_units)}</td>
                          <td>${it.usd}</td>
                          <td>{it.readings}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </>
          ) : null}
        </div>
      )}

      {tab === 'deltas' && (
        <div className="card">
          {deltaLoading ? (
            <Loading />
          ) : deltas.length === 0 ? (
            <Empty>该区间暂无增量流水</Empty>
          ) : (
            <>
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>时间</th>
                      <th>渠道</th>
                      <th>原单位</th>
                      <th>新单位</th>
                      <th>增量单位</th>
                      <th>每单位</th>
                      <th>金额（USD）</th>
                    </tr>
                  </thead>
                  <tbody>
                    {deltas.map((d) => (
                      <tr key={d.id}>
                        <td className="small">{formatTime(d.period_end)}</td>
                        <td>{channelName(d.channel_id)}</td>
                        <td>{formatNumber(d.from_units)}</td>
                        <td>{formatNumber(d.to_units)}</td>
                        <td>{formatNumber(d.delta_units)}</td>
                        <td>{d.per_unit}</td>
                        <td>${d.usd}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <Pager page={deltaPage} pageSize={PAGE_SIZE} total={deltaTotal} onChange={setDeltaPage} />
            </>
          )}
        </div>
      )}

      {tab === 'issues' && (
        <div className="card">
          <div className="row" style={{ marginBottom: 12 }}>
            <select
              value={issueState}
              onChange={(e) => {
                setIssueState(e.target.value)
                setIssuePage(1)
              }}
            >
              <option value="open">待处理</option>
              <option value="resolved">已处理</option>
              <option value="">全部</option>
            </select>
          </div>
          <Notice kind="info">
            回退、单位变化、主站渠道不存在等异常会暂停该渠道入账并在此展示，人工核对后可标记为已处理。
          </Notice>
          {issueLoading ? (
            <Loading />
          ) : issues.length === 0 ? (
            <Empty>暂无异常记录</Empty>
          ) : (
            <>
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>ID</th>
                      <th>时间</th>
                      <th>渠道</th>
                      <th>类型</th>
                      <th>详情</th>
                      <th>上次 / 本次单位</th>
                      <th>状态</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    {issues.map((it) => (
                      <tr key={it.id}>
                        <td>{it.id}</td>
                        <td className="small">{formatTime(it.created_at)}</td>
                        <td>{channelName(it.channel_id)}</td>
                        <td>
                          <Badge tone="danger">{ISSUE_KIND_LABEL[it.kind] || it.kind}</Badge>
                        </td>
                        <td className="wrap small" style={{ maxWidth: 320 }}>
                          {it.detail}
                        </td>
                        <td className="small">
                          {formatNumber(it.prev_units)} / {formatNumber(it.cur_units)}
                        </td>
                        <td>{it.state === 'open' ? <Badge tone="danger">待处理</Badge> : <Badge tone="success">已处理</Badge>}</td>
                        <td>
                          {it.state === 'open' && (isSuper || isL1) && (
                            <button className="btn small" onClick={() => void resolveIssue(it.id)}>
                              标记已处理
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <Pager page={issuePage} pageSize={PAGE_SIZE} total={issueTotal} onChange={setIssuePage} />
            </>
          )}
        </div>
      )}
    </>
  )
}

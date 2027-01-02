import { useCallback, useEffect, useState } from 'react'
import { api } from '../lib/api'
import type { AuditLog, MainSite, Page } from '../lib/types'
import { Badge, Empty, ErrorBanner, Field, Loading, Notice, Pager } from '../components/ui'
import { formatTime } from '../lib/format'

const PAGE_SIZE = 20

export default function Settings() {
  const [tab, setTab] = useState<'site' | 'settings' | 'audit'>('site')
  return (
    <>
      <div className="card">
        <div className="row">
          <button className={`btn ${tab === 'site' ? 'primary' : ''}`} onClick={() => setTab('site')}>
            主站连接
          </button>
          <button className={`btn ${tab === 'settings' ? 'primary' : ''}`} onClick={() => setTab('settings')}>
            同步与重试
          </button>
          <button className={`btn ${tab === 'audit' ? 'primary' : ''}`} onClick={() => setTab('audit')}>
            审计日志
          </button>
        </div>
      </div>
      {tab === 'site' && <MainSitePanel />}
      {tab === 'settings' && <RuntimeSettingsPanel />}
      {tab === 'audit' && <AuditPanel />}
    </>
  )
}

function MainSitePanel() {
  const [site, setSite] = useState<MainSite | null>(null)
  const [endpoint, setEndpoint] = useState('')
  const [token, setToken] = useState('')
  const [userId, setUserId] = useState('0')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const res = await api.get<MainSite>('/main-site')
      setSite(res)
      setEndpoint(res.endpoint || '')
      setUserId(String(res.admin_user_id || 0))
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [])
  useEffect(() => {
    void load()
  }, [load])

  const save = async () => {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await api.put('/main-site', { endpoint: endpoint.trim(), admin_token: token.trim(), admin_user_id: Number(userId) || 0 })
      setToken('')
      setNotice('主站配置已保存；请点击「测试连接」验证并刷新 quota_per_unit')
      await load()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const test = async () => {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const res = await api.post<{ ok: boolean; version: string; quota_per_unit: number; remote_user: { username: string; role: number } }>('/main-site/test')
      setNotice(`连接成功：主站版本 ${res.version || '未知'}，quota_per_unit=${res.quota_per_unit}，管理员 ${res.remote_user.username} (role=${res.remote_user.role})`)
      await load()
    } catch (e) {
      setError((e as Error).message)
      await load()
    } finally {
      setBusy(false)
    }
  }

  if (loading) return <Loading />
  return (
    <div className="card">
      <h2>主站连接（new-api，一期仅一个主站）</h2>
      <Notice kind="info">
        Hub 使用主站管理员 Access Token 调用 <span className="mono">/api/channel/</span> 系列接口创建/更新/启停/删除渠道并拉取渠道用量。Token 以 AES-256-GCM 加密保存，页面只显示尾 4 位；未配置 <span className="mono">SUPPLY_ENCRYPTION_KEY</span> 时拒绝保存凭证。
      </Notice>
      <ErrorBanner error={error} onClose={() => setError('')} />
      {notice && <Notice kind="success">{notice}</Notice>}
      {site && (
        <div className="row" style={{ gap: 20, marginBottom: 12 }}>
          <span>
            当前状态：
            {site.endpoint ? (
              site.last_check_ok ? (
                <Badge tone="success">最近检查通过（{formatTime(site.last_checked_at)}）</Badge>
              ) : site.last_checked_at ? (
                <Badge tone="danger">最近检查失败（{formatTime(site.last_checked_at)}）</Badge>
              ) : (
                <Badge>未检查</Badge>
              )
            ) : (
              <Badge>未配置</Badge>
            )}
          </span>
          <span>
            已存 token：<span className="mono">{site.admin_token_hint ? `••••${site.admin_token_hint}` : '未设置'}</span>
          </span>
          <span>quota_per_unit：{site.quota_per_unit || '-'}</span>
        </div>
      )}
      {site?.last_check_error && <div className="alert error wrap">最近错误：{site.last_check_error}</div>}
      <div className="form-grid">
        <Field label="主站地址" hint="例如 http://127.0.0.1:3000">
          <input type="text" value={endpoint} onChange={(e) => setEndpoint(e.target.value)} placeholder="https://new-api.example.com" />
        </Field>
        <Field label="管理员用户 ID（New-Api-User 头）" hint="主站管理员账号的数字 ID">
          <input type="number" value={userId} onChange={(e) => setUserId(e.target.value)} />
        </Field>
        <Field label="管理员 Access Token" full hint="留空表示保持现有 token 不变；填写后将覆盖并加密保存">
          <input type="password" value={token} onChange={(e) => setToken(e.target.value)} autoComplete="new-password" placeholder={site?.admin_token_hint ? '••••••••（不修改）' : '粘贴主站系统访问令牌'} />
        </Field>
      </div>
      <div className="row">
        <button className="btn primary" disabled={busy || !endpoint.trim()} onClick={() => void save()}>
          {busy ? '处理中…' : '保存'}
        </button>
        <button className="btn" disabled={busy || !site?.endpoint} onClick={() => void test()}>
          测试连接
        </button>
      </div>
    </div>
  )
}

function RuntimeSettingsPanel() {
  const [interval, setInterval] = useState('300')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  useEffect(() => {
    api
      .get<Record<string, string>>('/settings')
      .then((v) => setInterval(v.usage_pull_interval_seconds || '300'))
      .catch((e) => setError((e as Error).message))
      .finally(() => setLoading(false))
  }, [])

  const save = async () => {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const res = await api.put<Record<string, string>>('/settings', { usage_pull_interval_seconds: interval.trim() })
      setInterval(res.usage_pull_interval_seconds || interval)
      setNotice('已保存；新的拉取间隔在下一个周期生效')
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (loading) return <Loading />
  return (
    <div className="card">
      <h2>同步与重试</h2>
      <ErrorBanner error={error} onClose={() => setError('')} />
      {notice && <Notice kind="success">{notice}</Notice>}
      <div className="form-grid">
        <Field label="用量拉取间隔（秒）" hint="后台定时从主站拉取 active 渠道 used_quota 的间隔；最小 30。推送重试参数由部署环境变量 PUSH_RETRY_MAX / PUSH_RETRY_BASE_SECONDS 控制。">
          <input type="number" min={30} value={interval} onChange={(e) => setInterval(e.target.value)} />
        </Field>
      </div>
      <button className="btn primary" disabled={busy} onClick={() => void save()}>
        {busy ? '保存中…' : '保存'}
      </button>
    </div>
  )
}

function AuditPanel() {
  const [items, setItems] = useState<AuditLog[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const res = await api.get<Page<AuditLog>>('/audit-logs', { p: page, page_size: PAGE_SIZE })
      setItems(res.items || [])
      setTotal(res.total || 0)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [page])
  useEffect(() => {
    void load()
  }, [load])

  return (
    <div className="card">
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
                  <th>时间</th>
                  <th>操作人</th>
                  <th>动作</th>
                  <th>对象</th>
                  <th>详情</th>
                  <th>IP</th>
                </tr>
              </thead>
              <tbody>
                {items.map((a) => (
                  <tr key={a.id}>
                    <td>{a.id}</td>
                    <td className="small">{formatTime(a.created_at)}</td>
                    <td>#{a.actor_id}</td>
                    <td className="mono small">{a.action}</td>
                    <td className="small">
                      {a.target_type}#{a.target_id}
                    </td>
                    <td className="mono small wrap" style={{ maxWidth: 360 }}>
                      {a.detail}
                    </td>
                    <td className="small muted">{a.ip}</td>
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

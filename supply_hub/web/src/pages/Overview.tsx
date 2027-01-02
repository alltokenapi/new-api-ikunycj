import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../lib/api'
import type { Overview as OverviewData } from '../lib/types'
import { ErrorBanner, Loading } from '../components/ui'
import { useAuth } from '../lib/auth'

export default function Overview() {
  const { user } = useAuth()
  const [data, setData] = useState<OverviewData | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    api
      .get<OverviewData>('/overview')
      .then(setData)
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false))
  }, [])

  if (loading) return <Loading />
  if (error) return <ErrorBanner error={error} />
  if (!data) return null
  const c = data.channels
  return (
    <>
      <div className="grid-cards">
        <div className="card stat">
          <div className="label">今日用量（UTC {user?.role === 'supplier_l2' ? '仅自身' : '含下属'}）</div>
          <div className="value">${data.today.usd}</div>
          <div className="sub">{data.today.delta_units.toLocaleString()} quota 单位</div>
        </div>
        <div className="card stat">
          <div className="label">近 7 天用量</div>
          <div className="value">${data.week.usd}</div>
          <div className="sub">{data.week.delta_units.toLocaleString()} quota 单位</div>
        </div>
        <div className="card stat">
          <div className="label">本月用量</div>
          <div className="value">${data.month.usd}</div>
          <div className="sub">{data.month.delta_units.toLocaleString()} quota 单位</div>
        </div>
      </div>
      <div className="card">
        <h2>渠道状态</h2>
        <div className="grid-cards" style={{ marginBottom: 0 }}>
          <div className="stat">
            <div className="label">渠道总数</div>
            <div className="value">{c.total}</div>
          </div>
          <div className="stat">
            <div className="label">已生效</div>
            <div className="value" style={{ color: 'var(--success)' }}>
              {c.active}
            </div>
          </div>
          <div className="stat">
            <div className="label">草稿 / 待提交</div>
            <div className="value">{c.draft}</div>
          </div>
          <div className="stat">
            <div className="label">推送失败</div>
            <div className="value" style={{ color: c.push_failed ? 'var(--danger)' : undefined }}>
              {c.push_failed}
            </div>
          </div>
          <div className="stat">
            <div className="label">已停用</div>
            <div className="value">{c.disabled}</div>
          </div>
        </div>
        <div className="mt12">
          <Link to="/channels">前往渠道管理 →</Link>
        </div>
      </div>
      <div className="card">
        <h2>账单口径说明</h2>
        <div className="muted small">
          用量由后台定时从主站渠道的累计 used_quota 做差得到（每 5 分钟一次），首次拉取只建立基线；金额按主站 quota_per_unit 折算为 USD（1 USD = 1,000,000 micro）。
          按供应商汇总时，一级供应商默认包含其下属二级供应商，可用「仅自身」开关切换。
        </div>
      </div>
    </>
  )
}

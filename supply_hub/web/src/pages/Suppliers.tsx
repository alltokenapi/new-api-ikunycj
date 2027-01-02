import { useCallback, useEffect, useMemo, useState } from 'react'
import { api } from '../lib/api'
import type { Page, User } from '../lib/types'
import { useAuth } from '../lib/auth'
import { Badge, Empty, ErrorBanner, Field, Loading, Modal, Notice } from '../components/ui'
import { ROLE_LABEL, formatTime } from '../lib/format'

export default function Suppliers() {
  const { user } = useAuth()
  const isSuper = user?.role === 'super_admin'
  const [items, setItems] = useState<User[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [keyword, setKeyword] = useState('')
  const [creating, setCreating] = useState(false)
  const [secret, setSecret] = useState<{ username: string; password: string } | null>(null)
  const [editing, setEditing] = useState<User | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const res = await api.get<Page<User>>('/suppliers', { keyword })
      setItems(res.items || [])
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [keyword])

  useEffect(() => {
    void load()
  }, [load])

  const l1List = useMemo(() => items.filter((x) => x.role === 'supplier_l1'), [items])
  const createL2ParentMissing = isSuper && l1List.length === 0

  const setStatus = async (u: User, status: number) => {
    if (status === 2 && !confirm(`确定停用 ${u.username} 吗？停用后该账号无法登录。${u.role === 'supplier_l1' ? '\n（一级停用不影响其下级二级账号登录）' : ''}`)) return
    try {
      await api.post(`/suppliers/${u.id}/status`, { status })
      await load()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  const resetPw = async (u: User) => {
    if (!confirm(`确定重置 ${u.username} 的密码吗？旧会话将全部失效。`)) return
    try {
      const res = await api.post<{ initial_password: string }>(`/suppliers/${u.id}/reset-password`)
      setSecret({ username: u.username, password: res.initial_password })
    } catch (e) {
      setError((e as Error).message)
    }
  }

  return (
    <>
      <Notice kind="warn">
        {isSuper
          ? '超级管理员可创建一级供应商；二级供应商由一级供应商自行创建（或在新建时选择所属一级）。一级供应商被停用不影响其下级二级账号登录。'
          : '一级供应商可创建和管理自己的二级供应商；按供应商汇总默认包含下属，可在账单页切换「仅自身」。'}
      </Notice>
      {secret && (
        <Modal
          title="初始密码（仅显示一次）"
          narrow
          onClose={() => setSecret(null)}
          footer={
            <button className="btn primary" onClick={() => setSecret(null)}>
              我已保存
            </button>
          }
        >
          <div className="muted small" style={{ marginBottom: 8 }}>
            请立即把账号与密码发给 <b>{secret.username}</b>，关闭后无法再次查看：
          </div>
          <div className="secret-box">
            用户名：{secret.username}
            <br />
            密码：{secret.password}
          </div>
        </Modal>
      )}
      {creating && (
        <CreateSupplierModal
          isSuper={isSuper}
          l1List={l1List}
          onClose={() => setCreating(false)}
          onCreated={async (username, password) => {
            setCreating(false)
            if (password) setSecret({ username, password })
            await load()
          }}
        />
      )}
      {editing && (
        <EditSupplierModal
          target={editing}
          onClose={() => setEditing(null)}
          onSaved={async () => {
            setEditing(null)
            await load()
          }}
        />
      )}
      <div className="card">
        <div className="row between" style={{ marginBottom: 12 }}>
          <div className="row">
            <input
              type="text"
              placeholder="搜索用户名/显示名"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && void load()}
            />
            <button className="btn" onClick={() => void load()}>
              搜索
            </button>
          </div>
          <button className="btn primary" onClick={() => setCreating(true)}>
            新建供应商
          </button>
        </div>
        {createL2ParentMissing && <div className="muted small" style={{ marginBottom: 8 }}>需先创建一级供应商，才能创建二级供应商。</div>}
        <ErrorBanner error={error} onClose={() => setError('')} />
        {loading ? (
          <Loading />
        ) : items.length === 0 ? (
          <Empty />
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>ID</th>
                  <th>用户名</th>
                  <th>显示名</th>
                  <th>角色</th>
                  <th>上级</th>
                  <th>状态</th>
                  <th>备注</th>
                  <th>创建时间</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {items.map((u) => {
                  const parent = items.find((x) => x.id === u.parent_id)
                  return (
                    <tr key={u.id}>
                      <td>{u.id}</td>
                      <td className="mono">{u.username}</td>
                      <td>{u.display_name || '-'}</td>
                      <td>{ROLE_LABEL[u.role] || u.role}</td>
                      <td>{parent ? parent.username : u.parent_id ? `#${u.parent_id}` : '-'}</td>
                      <td>{u.status === 1 ? <Badge tone="success">启用</Badge> : <Badge tone="danger">停用</Badge>}</td>
                      <td className="small muted">{u.remark || '-'}</td>
                      <td className="small muted">{formatTime(u.created_at)}</td>
                      <td className="actions">
                        <button className="btn small" onClick={() => setEditing(u)}>
                          编辑
                        </button>{' '}
                        {u.id !== user?.id && (
                          <>
                            {u.status === 1 ? (
                              <button className="btn small danger" onClick={() => void setStatus(u, 2)}>
                                停用
                              </button>
                            ) : (
                              <button className="btn small" onClick={() => void setStatus(u, 1)}>
                                启用
                              </button>
                            )}{' '}
                            <button className="btn small" onClick={() => void resetPw(u)}>
                              重置密码
                            </button>
                          </>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </>
  )
}

function CreateSupplierModal({
  isSuper,
  l1List,
  onClose,
  onCreated,
}: {
  isSuper: boolean
  l1List: User[]
  onClose: () => void
  onCreated: (username: string, password: string) => Promise<void>
}) {
  const [role, setRole] = useState(isSuper ? 'supplier_l1' : 'supplier_l2')
  const [parentId, setParentId] = useState<string>('')
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [remark, setRemark] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const submit = async () => {
    if (username.trim().length < 3) {
      setError('用户名至少 3 位')
      return
    }
    if (isSuper && role === 'supplier_l2' && !parentId) {
      setError('请选择所属一级供应商')
      return
    }
    setBusy(true)
    setError('')
    try {
      const res = await api.post<{ user: User; initial_password: string }>('/suppliers', {
        username: username.trim(),
        display_name: displayName.trim(),
        role: isSuper ? role : 'supplier_l2',
        parent_id: isSuper && role === 'supplier_l2' ? Number(parentId) : 0,
        password,
        remark: remark.trim(),
      })
      await onCreated(res.user.username, res.initial_password)
    } catch (e) {
      setError((e as Error).message)
      setBusy(false)
    }
  }

  return (
    <Modal
      title="新建供应商"
      narrow
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose}>
            取消
          </button>
          <button className="btn primary" disabled={busy} onClick={() => void submit()}>
            {busy ? '创建中…' : '创建'}
          </button>
        </>
      }
    >
      <ErrorBanner error={error} />
      {isSuper && (
        <Field label="角色">
          <select value={role} onChange={(e) => setRole(e.target.value)}>
            <option value="supplier_l1">一级供应商</option>
            <option value="supplier_l2" disabled={l1List.length === 0}>
              二级供应商{l1List.length === 0 ? '（需先创建一级供应商）' : ''}
            </option>
          </select>
        </Field>
      )}
      {isSuper && role === 'supplier_l2' && l1List.length === 0 && <Notice kind="warn">尚无可选的一级供应商，请先选择「一级供应商」角色创建。</Notice>}
      {isSuper && role === 'supplier_l2' && l1List.length > 0 && (
        <Field label="所属一级供应商">
          <select value={parentId} onChange={(e) => setParentId(e.target.value)}>
            <option value="">请选择</option>
            {l1List.map((x) => (
              <option key={x.id} value={x.id}>
                {x.display_name || x.username} ({x.username})
              </option>
            ))}
          </select>
        </Field>
      )}
      <Field label="用户名" hint="至少 3 位，登录用">
        <input type="text" value={username} onChange={(e) => setUsername(e.target.value)} autoFocus />
      </Field>
      <Field label="显示名">
        <input type="text" value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
      </Field>
      <Field label="初始密码" hint="留空则自动生成随机密码（创建后只显示一次）">
        <input type="text" value={password} onChange={(e) => setPassword(e.target.value)} />
      </Field>
      <Field label="备注">
        <input type="text" value={remark} onChange={(e) => setRemark(e.target.value)} />
      </Field>
    </Modal>
  )
}

function EditSupplierModal({ target, onClose, onSaved }: { target: User; onClose: () => void; onSaved: () => Promise<void> }) {
  const [displayName, setDisplayName] = useState(target.display_name || '')
  const [remark, setRemark] = useState(target.remark || '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const submit = async () => {
    setBusy(true)
    setError('')
    try {
      await api.put(`/suppliers/${target.id}`, { display_name: displayName.trim(), remark: remark.trim() })
      await onSaved()
    } catch (e) {
      setError((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <Modal
      title={`编辑 ${target.username}`}
      narrow
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose}>
            取消
          </button>
          <button className="btn primary" disabled={busy} onClick={() => void submit()}>
            {busy ? '保存中…' : '保存'}
          </button>
        </>
      }
    >
      <ErrorBanner error={error} />
      <Field label="显示名">
        <input type="text" value={displayName} onChange={(e) => setDisplayName(e.target.value)} autoFocus />
      </Field>
      <Field label="备注">
        <textarea value={remark} onChange={(e) => setRemark(e.target.value)} rows={3} />
      </Field>
    </Modal>
  )
}

import { useState } from 'react'
import { api } from '../lib/api'
import { useAuth } from '../lib/auth'
import { ErrorBanner, Field, Notice } from '../components/ui'
import { ROLE_LABEL, formatTime } from '../lib/format'

export default function Profile() {
  const { user } = useAuth()
  const [oldPw, setOldPw] = useState('')
  const [newPw, setNewPw] = useState('')
  const [confirmPw, setConfirmPw] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const submit = async () => {
    setError('')
    setNotice('')
    if (!oldPw || !newPw) {
      setError('请填写原密码和新密码')
      return
    }
    if (newPw.length < 8) {
      setError('新密码至少 8 位')
      return
    }
    if (newPw !== confirmPw) {
      setError('两次输入的新密码不一致')
      return
    }
    setBusy(true)
    try {
      await api.post('/auth/change-password', { old_password: oldPw, new_password: newPw })
      setOldPw('')
      setNewPw('')
      setConfirmPw('')
      setNotice('密码已修改')
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <div className="card">
        <h2>账号信息</h2>
        <table>
          <tbody>
            <tr>
              <th style={{ width: 120 }}>用户名</th>
              <td className="mono">{user?.username}</td>
            </tr>
            <tr>
              <th>显示名</th>
              <td>{user?.display_name || '-'}</td>
            </tr>
            <tr>
              <th>角色</th>
              <td>{user ? ROLE_LABEL[user.role] || user.role : '-'}</td>
            </tr>
            <tr>
              <th>创建时间</th>
              <td>{user ? formatTime(user.created_at) : '-'}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div className="card" style={{ maxWidth: 520 }}>
        <h2>修改密码</h2>
        <ErrorBanner error={error} onClose={() => setError('')} />
        {notice && <Notice kind="success">{notice}</Notice>}
        <Field label="原密码">
          <input type="password" value={oldPw} onChange={(e) => setOldPw(e.target.value)} autoComplete="current-password" />
        </Field>
        <Field label="新密码" hint="至少 8 位">
          <input type="password" value={newPw} onChange={(e) => setNewPw(e.target.value)} autoComplete="new-password" />
        </Field>
        <Field label="确认新密码">
          <input type="password" value={confirmPw} onChange={(e) => setConfirmPw(e.target.value)} autoComplete="new-password" />
        </Field>
        <button className="btn primary" disabled={busy} onClick={() => void submit()}>
          {busy ? '提交中…' : '修改密码'}
        </button>
      </div>
    </>
  )
}

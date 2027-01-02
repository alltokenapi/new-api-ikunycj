export function formatTime(unix?: number): string {
  if (!unix) return '-'
  const d = new Date(unix * 1000)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

export function formatDay(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getUTCFullYear()}-${p(d.getUTCMonth() + 1)}-${p(d.getUTCDate())}`
}

export function daysAgoUTC(n: number): string {
  const d = new Date()
  d.setUTCDate(d.getUTCDate() - n)
  return formatDay(d)
}

export function todayUTC(): string {
  return formatDay(new Date())
}

export function formatNumber(n: number): string {
  return new Intl.NumberFormat('en-US').format(n)
}

export const ROLE_LABEL: Record<string, string> = {
  super_admin: '超级管理员',
  supplier_l1: '一级供应商',
  supplier_l2: '二级供应商',
}

export const CHANNEL_STATUS_LABEL: Record<string, string> = {
  draft: '草稿',
  testing: '测试中',
  tested: '已通过测试',
  failed_test: '测试失败',
  pushing: '推送中',
  push_failed: '推送失败',
  active: '已生效',
  disabled: '已停用',
}

export const CHANNEL_STATUS_TONE: Record<string, string> = {
  draft: 'muted',
  testing: 'info',
  tested: 'info',
  failed_test: 'danger',
  pushing: 'info',
  push_failed: 'danger',
  active: 'success',
  disabled: 'muted',
}

export const ACTION_LABEL: Record<string, string> = {
  create: '创建',
  update: '更新',
  status: '启停',
  delete: '删除',
}

export const JOB_STATE_LABEL: Record<string, string> = {
  pending: '等待重试',
  running: '执行中',
  succeeded: '成功',
  failed: '失败',
}

export const ISSUE_KIND_LABEL: Record<string, string> = {
  regress: '用量回退',
  unit_change: '单位变化',
  absent: '主站渠道不存在',
}

export const SYNC_TYPE_LABEL: Record<string, string> = {
  usage_pull: '用量拉取',
  push_retry: '推送重试',
  main_site_check: '主站检查',
  manual_push: '手动推送',
}

export type Role = 'super_admin' | 'supplier_l1' | 'supplier_l2'

export interface User {
  id: number
  username: string
  display_name: string
  role: Role
  parent_id: number
  root_l1_id: number
  status: number
  remark: string
  created_at: number
}

export type ChannelStatus =
  | 'draft'
  | 'testing'
  | 'tested'
  | 'failed_test'
  | 'pushing'
  | 'push_failed'
  | 'active'
  | 'disabled'

export interface Channel {
  id: number
  owner_id: number
  owner_name?: string
  root_l1_id: number
  name: string
  type: number
  base_url: string
  key_hint: string
  key_version: number
  openai_organization: string
  models: string
  group: string
  priority: number
  weight: number
  model_mapping: string
  status_code_mapping: string
  param_override: string
  header_override: string
  setting: string
  settings: string
  other: string
  tag: string
  auto_ban: number
  add_mode: string
  is_multi_key: boolean
  multi_key_strategy: string
  multi_key_size: number
  test_model: string
  endpoint_type: string
  remark: string
  status: ChannelStatus
  test_supported: boolean
  last_test_ok: boolean
  last_test_error: string
  last_test_at: number
  response_time_ms: number
  remote_channel_id: number
  remote_synced_at: number
  remote_sync_error: string
  created_at: number
  updated_at: number
}

export interface ChannelTest {
  id: number
  channel_id: number
  ok: number
  model: string
  request_path: string
  http_status: number
  response_time_ms: number
  error: string
  created_at: number
}

export interface PushJob {
  id: number
  channel_id: number
  action: string
  payload: string
  state: 'pending' | 'running' | 'succeeded' | 'failed'
  attempts: number
  started_at: number
  next_retry_at: number
  last_error: string
  created_at: number
  updated_at: number
  finished_at: number
}

export interface SummaryItem {
  key: string
  label?: string
  delta_units: number
  delta_micro: number
  usd: string
  readings: number
}

export interface SummaryResult {
  group_by: string
  from: string
  to: string
  scope: string
  items: SummaryItem[]
  delta_units: number
  delta_micro: number
  usd: string
}

export interface DeltaRow {
  id: number
  channel_id: number
  owner_id: number
  from_units: number
  to_units: number
  delta_units: number
  delta_micro: number
  usd: string
  per_unit: number
  period_start: number
  period_end: number
  created_at: number
}

export interface UsageIssue {
  id: number
  channel_id: number
  kind: string
  state: string
  detail: string
  prev_units: number
  cur_units: number
  created_at: number
  resolved_at: number
  resolved_by: number
}

export interface SyncJob {
  id: number
  type: string
  trigger: string
  state: string
  summary: string
  error: string
  started_at: number
  finished_at: number
  created_at: number
}

export interface AuditLog {
  id: number
  actor_id: number
  action: string
  target_type: string
  target_id: number
  detail: string
  ip: string
  created_at: number
}

export interface MainSite {
  endpoint: string
  admin_token_hint: string
  admin_user_id: number
  quota_per_unit: number
  last_checked_at: number
  last_check_ok: boolean
  last_check_error: string
}

export interface Overview {
  today: { delta_units: number; delta_micro: number; usd: string }
  week: { delta_units: number; delta_micro: number; usd: string }
  month: { delta_units: number; delta_micro: number; usd: string }
  channels: { total: number; active: number; draft: number; push_failed: number; disabled: number }
}

export interface Page<T> {
  items: T[]
  total: number
  page?: number
  page_size?: number
}

export interface TestResultView {
  ok: boolean
  model: string
  request_path: string
  http_status: number
  response_time_ms: number
  error: string
  channel: Channel
}

export interface PullSummary {
  checked: number
  updated: number
  deltas: number
  issues: number
  baseline: number
  failed: number
}

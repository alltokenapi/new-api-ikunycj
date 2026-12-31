/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
// ============================================================================
// Common API envelope
// ============================================================================

export type ApiResponse<T> = {
  success: boolean
  message?: string
  data?: T
}

export type PageInfo<T> = {
  page: number
  page_size: number
  total: number
  items: T[]
}

// ============================================================================
// Upstream
// ============================================================================

export type SupplyUpstream = {
  id: number
  name: string
  endpoint: string
  auth_type: string
  token_hint: string
  user_id_header: number
  default_channel_setting: string
  mode: string
  quota_per_unit: number
  quota_per_unit_at: number
  remote_user_id: number
  remote_username: string
  remote_role: number
  min_interval_seconds: number
  last_sync_at: number
  last_sync_state: string
  last_error: string
  consecutive_failures: number
  remark: string
  created_by: number
  created_at: number
  updated_at: number
  open_issues: number
  binding_count: number
  encrypt_ready: boolean
}

// ============================================================================
// Binding
// ============================================================================

export type SupplyBinding = {
  id: number
  upstream_id: number
  remote_id: number
  remote_name: string
  local_channel_id: number
  supplier_user_id: number
  task_id: number
  phase: string
  read_issue: string
  baseline_set: number
  last_raw_units: number
  last_per_unit: number
  last_observed_at: number
  last_remote_status: number
  tracked_from: number
  tracked_until: number
  archived_at: number
  version: number
  created_by: number
  created_at: number
  updated_at: number
}

// ============================================================================
// Usage issue
// ============================================================================

export type SupplyUsageIssue = {
  id: number
  upstream_id: number
  binding_id: number
  kind: string
  state: string
  detail: string
  prev_units: number
  cur_units: number
  prev_per_unit: number
  cur_per_unit: number
  note: string
  resolved_by: number
  resolved_at: number
  created_at: number
  updated_at: number
}

export type IssueResolution = {
  issue: SupplyUsageIssue
  action: string
  binding_id?: number
  upstream_id?: number
  upstream_mode?: string
}

// ============================================================================
// Catalog
// ============================================================================

export type SupplyUpstreamChannel = {
  id: number
  upstream_id: number
  remote_id: number
  name: string
  type: number
  status: number
  models: string
  group_name: string
  used_quota: number
  priority: number
  weight: number
  tag: string
  remark: string
  synced_at: number
}

export type SupplyCatalogChannel = SupplyUpstreamChannel & {
  binding_id: number
  phase: string
}

export type SupplyCatalogGroup = {
  id: number
  upstream_id: number
  group_name: string
  description: string
  synced_at: number
}

export type SupplyCatalogModel = {
  id: number
  upstream_id: number
  model_name: string
  source: string
  synced_at: number
}

export type SupplyCatalogResult = {
  groups: SupplyCatalogGroup[]
  models: SupplyCatalogModel[]
  channels: SupplyCatalogChannel[]
  unbound_count: number
}

// ============================================================================
// Upstream default channel setting / detail / test / sync jobs
// ============================================================================

export type SupplyChannelSetting = {
  proxy?: string
  force_format?: boolean
  thinking_to_content?: boolean
  pass_through_body_enabled?: boolean
}

export type SupplyUpstreamDetail = {
  upstream: SupplyUpstream
  phase_counts: Record<string, number>
  has_credentials: boolean
}

export type SupplyUpstreamTestResult = {
  connected: boolean
  remote_user_id: number
  remote_username: string
  remote_role: number
  remote_status: number
  quota_per_unit: number
  quota_per_unit_raw: string
  upstream_version: string
  token_hint: string
}

export type SupplySyncJob = {
  id: number
  upstream_id: number
  kind: string
  trigger: string
  state: string
  started_at: number
  finished_at: number
  error: string
  summary: string
  created_at: number
}

// ============================================================================
// Usage summary / deltas / readings
// ============================================================================

export type UsageSummaryItem = {
  key: string
  label: string
  delta_units: number
  delta_micro: number
  usd: string
  readings: number
}

export type UsageSummary = {
  group_by: string
  from: string
  to: string
  items: UsageSummaryItem[]
  delta_units: number
  delta_micro: number
  usd: string
}

export type SupplyUsageDelta = {
  id: number
  upstream_id: number
  binding_id: number
  supplier_user_id: number
  from_units: number
  to_units: number
  delta_units: number
  per_unit: number
  delta_micro: number
  period_start: number
  period_end: number
  confirmed: number
  created_at: number
}

export type SupplyUsageReading = {
  id: number
  upstream_id: number
  binding_id: number
  observed_at: number
  raw_units: number
  per_unit: number
  delta_units: number
  delta_micro: number
  remote_status: number
  issue: string
  job_id: number
  created_at: number
}

// ============================================================================
// Model gaps
// ============================================================================

export type ModelGapChannel = {
  remote_id: number
  name: string
  group_name: string
  status: number
  bound: boolean
}

export type ModelGapSource = {
  upstream_id: number
  upstream_name: string
  in_model_list: boolean
  channels: ModelGapChannel[]
}

export type ModelGap = {
  model: string
  sources: ModelGapSource[]
}

export type ModelGapResult = {
  items: ModelGap[]
  total: number
}

// ============================================================================
// Suppliers
// ============================================================================

export type SupplySupplier = {
  id: number
  user_id: number
  enabled: number
  remark: string
  created_by: number
  created_at: number
  updated_at: number
  username?: string
  display_name?: string
  user_status?: number
}

export type SupplyUserOption = {
  id: number
  username: string
  display_name: string
  status?: number
}

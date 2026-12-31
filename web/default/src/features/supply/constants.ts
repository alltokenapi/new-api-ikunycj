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
import type { StatusVariant } from '@/components/status-badge'

export type SupplyBadgeConfig = {
  labelKey: string
  variant: StatusVariant
}

export const SUPPLY_PAGE_SIZE = 10

export const SUPPLY_PHASE_CONFIG: Record<string, SupplyBadgeConfig> = {
  queued: { labelKey: 'Queued', variant: 'neutral' },
  sending: { labelKey: 'Sending', variant: 'info' },
  unknown: { labelKey: 'Unknown', variant: 'warning' },
  active: { labelKey: 'Active', variant: 'success' },
  rejected: { labelKey: 'Rejected', variant: 'danger' },
  stopped: { labelKey: 'Stopped', variant: 'neutral' },
  archived: { labelKey: 'Archived', variant: 'neutral' },
}

export const SUPPLY_ISSUE_KIND_CONFIG: Record<string, SupplyBadgeConfig> = {
  regress: { labelKey: 'Regress', variant: 'danger' },
  absent: { labelKey: 'Absent', variant: 'warning' },
  unit_change: { labelKey: 'Unit Change', variant: 'warning' },
  unbound: { labelKey: 'Unbound', variant: 'info' },
}

export const SUPPLY_ISSUE_STATE_CONFIG: Record<string, SupplyBadgeConfig> = {
  open: { labelKey: 'Unresolved', variant: 'warning' },
  confirmed: { labelKey: 'Confirmed', variant: 'success' },
  reset: { labelKey: 'Reset', variant: 'info' },
  closed: { labelKey: 'Closed', variant: 'neutral' },
}

export const SUPPLY_UPSTREAM_MODE_CONFIG: Record<string, SupplyBadgeConfig> = {
  open: { labelKey: 'Open', variant: 'success' },
  read_only: { labelKey: 'Read Only', variant: 'info' },
  paused: { labelKey: 'Paused', variant: 'warning' },
  closed: { labelKey: 'Closed', variant: 'neutral' },
}

export const SUPPLY_ISSUE_KIND_FILTERS = [
  { value: 'regress', labelKey: 'Regress' },
  { value: 'absent', labelKey: 'Absent' },
  { value: 'unit_change', labelKey: 'Unit Change' },
  { value: 'unbound', labelKey: 'Unbound' },
] as const

export const SUPPLY_ISSUE_ACTIONS = [
  { value: 'confirm', labelKey: 'Confirm' },
  { value: 'reset', labelKey: 'Reset' },
  { value: 'close', labelKey: 'Close' },
] as const

export const SUPPLY_ISSUE_RESOLVE_HINTS: Record<string, string> = {
  regress:
    'The upstream used quota dropped below the last recorded value. Confirm or Reset uses the current value as the new baseline; Close stops tracking this binding.',
  absent:
    'The bound channel is missing upstream. Every action closes this issue and stops tracking the binding.',
  unit_change:
    'The upstream quota_per_unit changed. Confirm or Reset adopts the new value; Close pauses the upstream and keeps the current watermark.',
  unbound: 'This issue type cannot be resolved yet.',
}

export function isResolvableIssueKind(kind: string): boolean {
  return kind === 'regress' || kind === 'absent' || kind === 'unit_change'
}

export type SupplyIssueDetail = {
  reason?: string
  prev_units?: number
  cur_units?: number
  prev_per_unit?: number
  cur_per_unit?: number
  raw?: string
  binding_id?: number
  upstream_id?: number
}

export function parseIssueDetail(detail: string): SupplyIssueDetail {
  if (!detail) return {}
  try {
    const parsed: unknown = JSON.parse(detail)
    if (parsed && typeof parsed === 'object') {
      return parsed as SupplyIssueDetail
    }
  } catch {
    // Invalid detail JSON: fall back to raw text.
  }
  return {}
}

export const SUPPLY_SUMMARY_GROUPS = [
  { value: 'day', labelKey: 'By Day' },
  { value: 'upstream', labelKey: 'By Upstream' },
  { value: 'binding', labelKey: 'By Binding' },
  { value: 'supplier', labelKey: 'By Supplier' },
] as const

export const SUPPLY_READING_ISSUE_CONFIG: Record<string, SupplyBadgeConfig> = {
  first_seen: { labelKey: 'First Seen', variant: 'info' },
  regress: { labelKey: 'Regress', variant: 'danger' },
  absent: { labelKey: 'Absent', variant: 'warning' },
  unit_change: { labelKey: 'Unit Change', variant: 'warning' },
}

export const SUPPLY_BILLS_RANGE_PRESETS = [
  { value: '7', labelKey: 'Last 7 Days' },
  { value: '30', labelKey: 'Last 30 Days' },
] as const

export const SUPPLY_SYNC_STATE_CONFIG: Record<string, SupplyBadgeConfig> = {
  pending: { labelKey: 'Pending', variant: 'info' },
  running: { labelKey: 'Running', variant: 'info' },
  succeeded: { labelKey: 'Succeeded', variant: 'success' },
  failed: { labelKey: 'Failed', variant: 'danger' },
}

export const SUPPLY_SYNC_KIND_OPTIONS = [
  { value: 'all', labelKey: 'All' },
  { value: 'catalog', labelKey: 'Catalog' },
  { value: 'usage', labelKey: 'Usage' },
] as const

export const SUPPLY_SYNC_TRIGGER_CONFIG: Record<string, SupplyBadgeConfig> = {
  manual: { labelKey: 'Manual', variant: 'info' },
  schedule: { labelKey: 'Schedule', variant: 'neutral' },
}

export const SUPPLY_LAST_SYNC_STATE_CONFIG: Record<string, SupplyBadgeConfig> =
  {
    ok: { labelKey: 'OK', variant: 'success' },
    partial: { labelKey: 'Partial', variant: 'warning' },
    failed: { labelKey: 'Failed', variant: 'danger' },
  }

export const SUPPLY_MODE_OPTIONS = [
  { value: 'open', labelKey: 'Open' },
  { value: 'read_only', labelKey: 'Read Only' },
  { value: 'paused', labelKey: 'Paused' },
  { value: 'closed', labelKey: 'Closed' },
] as const

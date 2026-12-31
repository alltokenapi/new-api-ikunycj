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
import { AxiosError } from 'axios'

import type { StatusVariant } from '@/components/status-badge'
import {
  CHANNEL_STATUS_CONFIG,
  CHANNEL_TYPES,
} from '@/features/channels/constants'

import { type SupplyBadgeConfig, parseIssueDetail } from './constants'
import type { SupplyUsageIssue } from './types'

export function resolveBadgeConfig(
  map: Record<string, SupplyBadgeConfig>,
  key: string
): SupplyBadgeConfig {
  return map[key] ?? { labelKey: key || 'Unknown', variant: 'neutral' }
}

export function getChannelTypeLabel(
  type: number,
  translate: (key: string) => string
): string {
  const map = CHANNEL_TYPES as Record<number, string>
  return translate(map[type] ?? 'Unknown')
}

export function getChannelStatusBadge(status: number): SupplyBadgeConfig {
  const map = CHANNEL_STATUS_CONFIG as Record<
    number,
    { label: string; variant: StatusVariant }
  >
  const cfg = map[status]
  if (!cfg) return { labelKey: 'Unknown', variant: 'neutral' }
  return { labelKey: cfg.label, variant: cfg.variant }
}

export function formatIssueDetail(
  issue: SupplyUsageIssue,
  translate: (key: string) => string
): string {
  const detail = parseIssueDetail(issue.detail)
  if (issue.kind === 'regress') {
    return `${translate('Used Quota')}: ${issue.prev_units} → ${issue.cur_units}`
  }
  if (issue.kind === 'absent') {
    return translate('Channel Missing')
  }
  if (issue.kind === 'unit_change') {
    if (detail.reason === 'invalid_value') {
      return `${translate('Invalid quota_per_unit')}: ${detail.raw ?? '-'}`
    }
    const base = `${translate('Quota Per Unit')}: ${issue.prev_per_unit} → ${issue.cur_per_unit}`
    if (detail.raw) return `${base} (${detail.raw})`
    return base
  }
  if (issue.kind === 'unbound') {
    return translate('Unbound')
  }
  return issue.detail || '-'
}

export function getErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof AxiosError) {
    const data = error.response?.data as { message?: string } | undefined
    return data?.message || error.message || fallback
  }
  return fallback
}

export function formatMicroUSD(micro: number): string {
  const sign = micro < 0 ? '-' : ''
  const abs = Math.abs(Math.trunc(micro))
  const whole = Math.floor(abs / 1_000_000)
  const frac = String(abs % 1_000_000).padStart(6, '0')
  return `${sign}${whole}.${frac}`
}

const UTC_DAY_RE = /^(\d{4})-(\d{2})-(\d{2})$/

/** 返回相对今天（UTC）偏移 daysAgo 天的 YYYY-MM-DD。 */
export function utcDaysAgo(daysAgo: number): string {
  const now = new Date()
  const day = new Date(
    Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate())
  )
  day.setUTCDate(day.getUTCDate() - daysAgo)
  return day.toISOString().slice(0, 10)
}

/** 把 YYYY-MM-DD（UTC）转成当天 00:00:00 的 Unix 秒，可再偏移整数天；空或非法返回 0。 */
export function dayToUnix(day: string, dayOffset = 0): number {
  const match = UTC_DAY_RE.exec(day.trim())
  if (!match) return 0
  const year = Number(match[1])
  const month = Number(match[2])
  const date = Number(match[3])
  const ms = Date.UTC(year, month - 1, date) + dayOffset * 86_400_000
  if (Number.isNaN(ms)) return 0
  return Math.floor(ms / 1000)
}

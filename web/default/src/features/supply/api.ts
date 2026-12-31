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
import { api } from '@/lib/api'

import type {
  ApiResponse,
  IssueResolution,
  ModelGapResult,
  PageInfo,
  SupplyBinding,
  SupplyCatalogResult,
  SupplyChannelSetting,
  SupplySyncJob,
  SupplySupplier,
  SupplyUpstream,
  SupplyUpstreamDetail,
  SupplyUpstreamTestResult,
  SupplyUsageDelta,
  SupplyUsageIssue,
  SupplyUsageReading,
  SupplyUserOption,
  UsageSummary,
} from './types'

export type SupplyBindingsQuery = {
  upstream_id?: number
  supplier_user_id?: number
  phase?: string
  keyword?: string
  p: number
  page_size: number
}

export type SupplyIssuesQuery = {
  state?: string
  upstream_id?: number
  binding_id?: number
  kind?: string
  p: number
  page_size: number
}

export type ResolveIssuePayload = {
  action: string
  note?: string
}

export type SupplyUsageSummaryQuery = {
  group_by?: string
  from?: string
  to?: string
  upstream_id?: number
  supplier_user_id?: number
  binding_id?: number
}

export type SupplyUsageDeltasQuery = {
  upstream_id?: number
  binding_id?: number
  from?: number
  to?: number
  p: number
  page_size: number
}

export type SupplyUsageReadingsQuery = {
  upstream_id?: number
  binding_id?: number
  p: number
  page_size: number
}

export type CreateBindingPayload = {
  upstream_id: number
  remote_id: number
  local_channel_id?: number
  supplier_user_id?: number
}

export async function getSupplyUpstreams(): Promise<
  ApiResponse<SupplyUpstream[]>
> {
  const res = await api.get('/api/supply/upstreams')
  return res.data
}

export type SupplyUpstreamUpsertPayload = {
  name: string
  endpoint: string
  auth_type?: string
  token?: string
  user_id_header: number
  min_interval_seconds: number
  mode: string
  remark: string
  default_channel_setting?: SupplyChannelSetting
}

export type SupplySyncJobsQuery = {
  upstream_id?: number
  state?: string
  p: number
  page_size: number
}

export async function getSupplyUpstreamDetail(
  id: number
): Promise<ApiResponse<SupplyUpstreamDetail>> {
  const res = await api.get(`/api/supply/upstreams/${id}`)
  return res.data
}

export async function createSupplyUpstream(
  payload: SupplyUpstreamUpsertPayload
): Promise<ApiResponse<SupplyUpstream>> {
  const res = await api.post('/api/supply/upstreams', payload, mutationConfig)
  return res.data
}

export async function updateSupplyUpstream(
  id: number,
  payload: SupplyUpstreamUpsertPayload
): Promise<ApiResponse<SupplyUpstream>> {
  const res = await api.put(
    `/api/supply/upstreams/${id}`,
    payload,
    mutationConfig
  )
  return res.data
}

export async function deleteSupplyUpstream(
  id: number
): Promise<ApiResponse<unknown>> {
  const res = await api.delete(`/api/supply/upstreams/${id}`, mutationConfig)
  return res.data
}

export async function testSupplyUpstream(
  id: number
): Promise<ApiResponse<SupplyUpstreamTestResult>> {
  const res = await api.post(
    `/api/supply/upstreams/${id}/test`,
    undefined,
    mutationConfig
  )
  return res.data
}

export async function syncSupplyUpstream(
  id: number,
  kind: string
): Promise<ApiResponse<{ job_id: number }>> {
  const res = await api.post(
    `/api/supply/upstreams/${id}/sync`,
    { kind },
    mutationConfig
  )
  return res.data
}

export async function getSupplySyncJobs(
  params: SupplySyncJobsQuery
): Promise<ApiResponse<PageInfo<SupplySyncJob>>> {
  const res = await api.get('/api/supply/sync-jobs', { params })
  return res.data
}

export async function getSupplyBindings(
  params: SupplyBindingsQuery
): Promise<ApiResponse<PageInfo<SupplyBinding>>> {
  const res = await api.get('/api/supply/bindings', { params })
  return res.data
}

export async function getSupplyUsageIssues(
  params: SupplyIssuesQuery
): Promise<ApiResponse<PageInfo<SupplyUsageIssue>>> {
  const res = await api.get('/api/supply/usage/issues', { params })
  return res.data
}

const mutationConfig = {
  skipBusinessError: true,
  skipErrorHandler: true,
} as const

export async function resolveSupplyUsageIssue(
  id: number,
  payload: ResolveIssuePayload
): Promise<ApiResponse<IssueResolution>> {
  const res = await api.post(
    `/api/supply/usage/issues/${id}/resolve`,
    payload,
    mutationConfig
  )
  return res.data
}

export async function reconcileSupplyBinding(
  id: number
): Promise<ApiResponse<SupplyBinding>> {
  const res = await api.post(
    `/api/supply/bindings/${id}/reconcile`,
    undefined,
    mutationConfig
  )
  return res.data
}

export async function createSupplyBinding(
  payload: CreateBindingPayload
): Promise<ApiResponse<SupplyBinding>> {
  const res = await api.post('/api/supply/bindings', payload, mutationConfig)
  return res.data
}

export async function getSupplyUpstreamCatalog(
  upstreamId: number
): Promise<ApiResponse<SupplyCatalogResult>> {
  const res = await api.get(`/api/supply/upstreams/${upstreamId}/catalog`)
  return res.data
}

export async function getSupplyUsageSummary(
  params: SupplyUsageSummaryQuery
): Promise<ApiResponse<UsageSummary>> {
  const res = await api.get('/api/supply/usage/summary', { params })
  return res.data
}

export async function getSupplyUsageDeltas(
  params: SupplyUsageDeltasQuery
): Promise<ApiResponse<PageInfo<SupplyUsageDelta>>> {
  const res = await api.get('/api/supply/usage/deltas', { params })
  return res.data
}

export async function getSupplyUsageReadings(
  params: SupplyUsageReadingsQuery
): Promise<ApiResponse<PageInfo<SupplyUsageReading>>> {
  const res = await api.get('/api/supply/usage/readings', { params })
  return res.data
}

export async function getSupplyModelGaps(
  upstreamId?: number
): Promise<ApiResponse<ModelGapResult>> {
  const res = await api.get('/api/supply/model-gaps', {
    params: upstreamId ? { upstream_id: upstreamId } : undefined,
  })
  return res.data
}

export type UpsertSupplierPayload = {
  user_id: number
  remark: string
}

export async function getSupplySuppliers(): Promise<
  ApiResponse<SupplySupplier[]>
> {
  const res = await api.get('/api/supply/suppliers')
  return res.data
}

export async function upsertSupplySupplier(
  payload: UpsertSupplierPayload
): Promise<ApiResponse<SupplySupplier>> {
  const res = await api.post('/api/supply/suppliers', payload, mutationConfig)
  return res.data
}

export async function deleteSupplySupplier(
  userId: number
): Promise<ApiResponse<{ user_id: number }>> {
  const res = await api.delete('/api/supply/suppliers', {
    params: { user_id: userId },
    ...mutationConfig,
  })
  return res.data
}

export async function assignSupplyBindingSupplier(
  id: number,
  supplierUserId: number
): Promise<ApiResponse<SupplyBinding>> {
  const res = await api.post(
    `/api/supply/bindings/${id}/assign`,
    { supplier_user_id: supplierUserId },
    mutationConfig
  )
  return res.data
}

export async function searchSupplyUsers(
  keyword: string
): Promise<ApiResponse<PageInfo<SupplyUserOption>>> {
  const res = await api.get('/api/user/search', {
    params: { keyword, p: 1, page_size: 10 },
  })
  return res.data
}

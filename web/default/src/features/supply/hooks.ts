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
import { useQuery } from '@tanstack/react-query'

import {
  type SupplyBindingsQuery,
  type SupplyIssuesQuery,
  type SupplySyncJobsQuery,
  type SupplyUsageDeltasQuery,
  type SupplyUsageReadingsQuery,
  type SupplyUsageSummaryQuery,
  getSupplyBindings,
  getSupplySyncJobs,
  getSupplyUpstreams,
  getSupplyUsageDeltas,
  getSupplyModelGaps,
  getSupplySuppliers,
  getSupplyUsageIssues,
  getSupplyUsageReadings,
  getSupplyUsageSummary,
} from './api'
import { SUPPLY_PAGE_SIZE } from './constants'

export const supplyQueryKeys = {
  all: ['supply'] as const,
  upstreams: ['supply', 'upstreams'] as const,
  issues: (params: SupplyIssuesQuery) => ['supply', 'issues', params] as const,
  unknownBindings: (page: number) =>
    ['supply', 'bindings', 'unknown', page] as const,
  bindings: (params: SupplyBindingsQuery) =>
    ['supply', 'bindings', params] as const,
  suppliers: ['supply', 'suppliers'] as const,
  catalog: (upstreamId: number) => ['supply', 'catalog', upstreamId] as const,
  summary: (params: SupplyUsageSummaryQuery) =>
    ['supply', 'usage', 'summary', params] as const,
  deltas: (params: SupplyUsageDeltasQuery) =>
    ['supply', 'usage', 'deltas', params] as const,
  readings: (params: SupplyUsageReadingsQuery) =>
    ['supply', 'usage', 'readings', params] as const,
  modelGaps: (upstreamId: number | undefined) =>
    ['supply', 'model-gaps', upstreamId ?? null] as const,
  syncJobs: (params: SupplySyncJobsQuery) =>
    ['supply', 'sync-jobs', params] as const,
}

export function useSupplyUpstreams() {
  return useQuery({
    queryKey: supplyQueryKeys.upstreams,
    queryFn: getSupplyUpstreams,
  })
}

export function useSupplyUsageIssues(params: SupplyIssuesQuery) {
  return useQuery({
    queryKey: supplyQueryKeys.issues(params),
    queryFn: () => getSupplyUsageIssues(params),
  })
}

export function useSupplyUnknownBindings(page: number) {
  return useQuery({
    queryKey: supplyQueryKeys.unknownBindings(page),
    queryFn: () =>
      getSupplyBindings({
        phase: 'unknown',
        p: page,
        page_size: SUPPLY_PAGE_SIZE,
      }),
  })
}

export function useSupplyUsageSummary(params: SupplyUsageSummaryQuery) {
  return useQuery({
    queryKey: supplyQueryKeys.summary(params),
    queryFn: () => getSupplyUsageSummary(params),
  })
}

export function useSupplyUsageDeltas(params: SupplyUsageDeltasQuery) {
  return useQuery({
    queryKey: supplyQueryKeys.deltas(params),
    queryFn: () => getSupplyUsageDeltas(params),
  })
}

export function useSupplyUsageReadings(params: SupplyUsageReadingsQuery) {
  return useQuery({
    queryKey: supplyQueryKeys.readings(params),
    queryFn: () => getSupplyUsageReadings(params),
  })
}

export function useSupplyModelGaps(upstreamId: number | undefined) {
  return useQuery({
    queryKey: supplyQueryKeys.modelGaps(upstreamId),
    queryFn: () => getSupplyModelGaps(upstreamId),
  })
}

export function useSupplyBindings(params: SupplyBindingsQuery) {
  return useQuery({
    queryKey: supplyQueryKeys.bindings(params),
    queryFn: () => getSupplyBindings(params),
  })
}

export function useSupplySuppliers() {
  return useQuery({
    queryKey: supplyQueryKeys.suppliers,
    queryFn: getSupplySuppliers,
  })
}

export function useSupplySyncJobs(params: SupplySyncJobsQuery) {
  return useQuery({
    queryKey: supplyQueryKeys.syncJobs(params),
    queryFn: () => getSupplySyncJobs(params),
  })
}

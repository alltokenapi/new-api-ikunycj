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
import { useSearch } from '@tanstack/react-router'
import { useMemo, useCallback, useState } from 'react'

import { useDebounce } from '@/hooks/use-debounce'

import {
  FILTER_ALL,
  SORT_OPTIONS,
  QUOTA_TYPES,
  ENDPOINT_TYPES,
  DEFAULT_TOKEN_UNIT,
  VIEW_MODES,
  type ViewMode,
} from '../constants'
import {
  extractAllTags,
  filterByEndpointType,
  filterByQuotaType,
  filterBySearch,
  filterByTag,
  filterByVendor,
  sortModels,
} from '../lib/filters'
import type { ModelOrder, PricingModel, TokenUnit } from '../types'

type FilterState = {
  search?: string
  sort?: string
  tokenUnit?: TokenUnit
  view?: ViewMode
  rechargePrice?: boolean
}

type FilterValues = {
  vendor: string[]
  quotaType: string[]
  endpointType: string[]
  tag: string[]
}

function createDefaultFilters(): FilterValues {
  return {
    vendor: [],
    quotaType: [],
    endpointType: [],
    tag: [],
  }
}

function arraysEqual(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((item, index) => item === b[index])
}

function filtersEqual(a: FilterValues, b: FilterValues): boolean {
  return (
    arraysEqual(a.vendor, b.vendor) &&
    arraysEqual(a.quotaType, b.quotaType) &&
    arraysEqual(a.endpointType, b.endpointType) &&
    arraysEqual(a.tag, b.tag)
  )
}

function toggleValue(
  values: string[],
  value: string,
  allValue: string
): string[] {
  if (value === allValue) return []
  return values.includes(value)
    ? values.filter((item) => item !== value)
    : [...values, value]
}

function toInitialValues(
  search: Record<string, unknown> | undefined
): FilterValues {
  const single = (value: unknown, allValue: string): string[] =>
    typeof value === 'string' && value && value !== allValue ? [value] : []
  return {
    vendor: single(search?.vendor, FILTER_ALL),
    quotaType: single(search?.quotaType, QUOTA_TYPES.ALL),
    endpointType: single(search?.endpointType, ENDPOINT_TYPES.ALL),
    tag: single(search?.tag, FILTER_ALL),
  }
}

function normalizeViewMode(value: unknown): ViewMode {
  if (value === VIEW_MODES.TABLE) {
    return VIEW_MODES.TABLE
  }
  return VIEW_MODES.CARD
}

export function useFilters(models: PricingModel[], modelOrder?: ModelOrder) {
  const search = useSearch({ from: '/pricing/' })
  const [filterState, setFilterState] = useState<FilterState>(() => ({
    search: search.search,
    sort: search.sort,
    tokenUnit: search.tokenUnit,
    view: search.view,
    rechargePrice: search.rechargePrice,
  }))
  const [draftFilters, setDraftFilters] = useState<FilterValues>(() =>
    toInitialValues(search as Record<string, unknown>)
  )
  const [appliedFilters, setAppliedFilters] = useState<FilterValues>(() =>
    toInitialValues(search as Record<string, unknown>)
  )

  const searchInput = filterState.search || ''
  const debouncedSearchInput = useDebounce(searchInput, 200)
  const sortBy = filterState.sort || SORT_OPTIONS.RECOMMENDED
  const tokenUnit: TokenUnit =
    filterState.tokenUnit === 'K' ? 'K' : DEFAULT_TOKEN_UNIT
  const viewMode = normalizeViewMode(filterState.view)
  const showRechargePrice = filterState.rechargePrice === true

  const updateFilters = useCallback((updates: Record<string, unknown>) => {
    setFilterState((prev) => {
      const next: Record<string, unknown> = { ...prev, ...updates }
      for (const key of Object.keys(next)) {
        if (next[key] === undefined || next[key] === null) {
          delete next[key]
        }
      }
      return next as FilterState
    })
  }, [])

  const toggleDraft = useCallback(
    (key: keyof FilterValues, value: string, allValue: string) => {
      setDraftFilters((current) => ({
        ...current,
        [key]: toggleValue(current[key], value, allValue),
      }))
    },
    []
  )

  const setSearchInput = useCallback(
    (v: string) => updateFilters({ search: v || undefined }),
    [updateFilters]
  )
  const setSortBy = useCallback(
    (v: string) =>
      updateFilters({ sort: v === SORT_OPTIONS.RECOMMENDED ? undefined : v }),
    [updateFilters]
  )
  const setVendorFilter = useCallback(
    (v: string) => toggleDraft('vendor', v, FILTER_ALL),
    [toggleDraft]
  )
  const setQuotaTypeFilter = useCallback(
    (v: string) => toggleDraft('quotaType', v, QUOTA_TYPES.ALL),
    [toggleDraft]
  )
  const setEndpointTypeFilter = useCallback(
    (v: string) => toggleDraft('endpointType', v, ENDPOINT_TYPES.ALL),
    [toggleDraft]
  )
  const setTagFilter = useCallback(
    (v: string) => toggleDraft('tag', v, FILTER_ALL),
    [toggleDraft]
  )
  const setTokenUnit = useCallback(
    (v: TokenUnit) =>
      updateFilters({ tokenUnit: v === DEFAULT_TOKEN_UNIT ? undefined : v }),
    [updateFilters]
  )
  const setViewMode = useCallback(
    (v: ViewMode) =>
      updateFilters({ view: v === VIEW_MODES.CARD ? undefined : v }),
    [updateFilters]
  )
  const setShowRechargePrice = useCallback(
    (v: boolean) => updateFilters({ rechargePrice: v || undefined }),
    [updateFilters]
  )

  const applyFilters = useCallback(() => {
    setAppliedFilters(draftFilters)
  }, [draftFilters])

  const availableTags = useMemo(() => {
    if (!models || models.length === 0) return []
    return extractAllTags(models)
  }, [models])

  const filteredModels = useMemo(() => {
    if (!models || models.length === 0) return []

    let result = filterBySearch(models, debouncedSearchInput)
    for (const vendor of appliedFilters.vendor) {
      result = filterByVendor(result, vendor)
    }
    for (const quotaType of appliedFilters.quotaType) {
      result = filterByQuotaType(result, quotaType)
    }
    for (const endpointType of appliedFilters.endpointType) {
      result = filterByEndpointType(result, endpointType)
    }
    for (const tag of appliedFilters.tag) {
      result = filterByTag(result, tag)
    }
    return sortModels(result, sortBy, modelOrder)
  }, [models, modelOrder, debouncedSearchInput, appliedFilters, sortBy])

  const hasActiveFilters = useMemo(
    () => !filtersEqual(appliedFilters, createDefaultFilters()),
    [appliedFilters]
  )

  const hasPendingChanges = useMemo(
    () => !filtersEqual(draftFilters, appliedFilters),
    [draftFilters, appliedFilters]
  )

  const activeFilterCount = useMemo(
    () =>
      appliedFilters.vendor.length +
      appliedFilters.quotaType.length +
      appliedFilters.endpointType.length +
      appliedFilters.tag.length,
    [appliedFilters]
  )

  const clearFilters = useCallback(() => {
    const defaults = createDefaultFilters()
    setDraftFilters(defaults)
    setAppliedFilters(defaults)
  }, [])

  const clearSearch = useCallback(() => {
    updateFilters({ search: undefined })
  }, [updateFilters])

  return {
    searchInput,
    sortBy,
    vendorFilter: draftFilters.vendor,
    quotaTypeFilter: draftFilters.quotaType,
    endpointTypeFilter: draftFilters.endpointType,
    tagFilter: draftFilters.tag,
    tokenUnit,
    viewMode,
    showRechargePrice,
    setSearchInput,
    setSortBy,
    setVendorFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    setTokenUnit,
    setViewMode,
    setShowRechargePrice,
    applyFilters,
    hasPendingChanges,
    filteredModels,
    hasActiveFilters,
    activeFilterCount,
    availableTags,
    clearFilters,
    clearSearch,
  }
}

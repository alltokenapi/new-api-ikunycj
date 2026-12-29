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
import { useCallback, useMemo, useState } from 'react'

import {
  ENDPOINT_TYPES,
  FILTER_ALL,
  QUOTA_TYPES,
  SORT_OPTIONS,
} from '@/features/pricing/constants'
import {
  extractAllTags,
  filterByEndpointType,
  filterByQuotaType,
  filterBySearch,
  filterByTag,
  filterByVendor,
  sortModels,
} from '@/features/pricing/lib'
import type { PricingModel } from '@/features/pricing/types'

import { matchesVideoCatalogName } from './video-catalog'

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

export function useModelSquareFilters(models: PricingModel[]) {
  const [searchInput, setSearchInput] = useState('')
  const [draftFilters, setDraftFilters] =
    useState<FilterValues>(createDefaultFilters)
  const [appliedFilters, setAppliedFilters] =
    useState<FilterValues>(createDefaultFilters)

  const toggleDraft = useCallback(
    (key: keyof FilterValues, value: string, allValue: string) => {
      setDraftFilters((current) => ({
        ...current,
        [key]: toggleValue(current[key], value, allValue),
      }))
    },
    []
  )

  const availableTags = useMemo(
    () => (models && models.length > 0 ? extractAllTags(models) : []),
    [models]
  )

  const filteredModels = useMemo(() => {
    if (!models || models.length === 0) return []
    const searchMatches = new Set(filterBySearch(models, searchInput))
    let result = models.filter(
      (model) =>
        searchMatches.has(model) ||
        (model.display_name &&
          matchesVideoCatalogName(model.display_name, searchInput))
    )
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
    return sortModels(result, SORT_OPTIONS.NAME)
  }, [models, searchInput, appliedFilters])

  const hasActiveFilters = useMemo(
    () => !filtersEqual(appliedFilters, createDefaultFilters()),
    [appliedFilters]
  )

  const hasPendingChanges = useMemo(
    () => !filtersEqual(draftFilters, appliedFilters),
    [draftFilters, appliedFilters]
  )

  const applyFilters = useCallback(() => {
    setAppliedFilters(draftFilters)
  }, [draftFilters])

  const clearFilters = useCallback(() => {
    const defaults = createDefaultFilters()
    setDraftFilters(defaults)
    setAppliedFilters(defaults)
  }, [])

  const clearSearch = useCallback(() => setSearchInput(''), [])

  return {
    searchInput,
    vendorFilter: draftFilters.vendor,
    quotaTypeFilter: draftFilters.quotaType,
    endpointTypeFilter: draftFilters.endpointType,
    tagFilter: draftFilters.tag,
    setSearchInput,
    setVendorFilter: useCallback(
      (value: string) => toggleDraft('vendor', value, FILTER_ALL),
      [toggleDraft]
    ),
    setQuotaTypeFilter: useCallback(
      (value: string) => toggleDraft('quotaType', value, QUOTA_TYPES.ALL),
      [toggleDraft]
    ),
    setEndpointTypeFilter: useCallback(
      (value: string) => toggleDraft('endpointType', value, ENDPOINT_TYPES.ALL),
      [toggleDraft]
    ),
    setTagFilter: useCallback(
      (value: string) => toggleDraft('tag', value, FILTER_ALL),
      [toggleDraft]
    ),
    applyFilters,
    hasPendingChanges,
    filteredModels,
    hasActiveFilters,
    showUnavailableVideos:
      appliedFilters.vendor.length === 0 &&
      appliedFilters.quotaType.length === 0 &&
      appliedFilters.tag.length === 0 &&
      appliedFilters.endpointType.every(
        (type) => type === ENDPOINT_TYPES.OPENAI_VIDEO
      ),
    clearFilters,
    clearSearch,
    availableTags,
  }
}

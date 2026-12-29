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
import { ChevronDown, Play, RotateCcw, X } from 'lucide-react'
import { memo, useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import {
  ENDPOINT_TYPES,
  FILTER_ALL,
  QUOTA_TYPES,
  UNASSIGNED_VENDOR,
  getEndpointTypeLabels,
  getQuotaTypeLabels,
} from '../constants'
import { filterByGroup, getModelQuotaType, parseTags } from '../lib/filters'
import type { PricingModel, PricingVendor } from '../types'

type FilterOption = {
  value: string
  label: string
  count?: number
  suffix?: string
  icon?: ReactNode
}

type FilterValue = string | string[]

type FilterSectionProps = {
  title: string
  value: FilterValue
  options: FilterOption[]
  onChange: (value: string) => void
}

export interface PricingSidebarProps {
  quotaTypeFilter: FilterValue
  endpointTypeFilter: FilterValue
  vendorFilter: FilterValue
  groupFilter?: FilterValue
  tagFilter: FilterValue
  onQuotaTypeChange: (value: string) => void
  onEndpointTypeChange: (value: string) => void
  onVendorChange: (value: string) => void
  onGroupChange?: (value: string) => void
  onTagChange: (value: string) => void
  vendors: PricingVendor[]
  groups?: string[]
  groupRatios?: Record<string, number>
  tags: string[]
  models: PricingModel[]
  hasActiveFilters: boolean
  onClearFilters: () => void
  onApply?: () => void
  applyDisabled?: boolean
  className?: string
}

function formatGroupRatio(ratio: number | undefined): string | undefined {
  if (ratio == null) return undefined
  const formatted = Number.isInteger(ratio)
    ? ratio.toString()
    : ratio.toFixed(3).replace(/0+$/, '').replace(/\.$/, '')
  return `x${formatted}`
}

function countBy(
  models: PricingModel[],
  predicate: (model: PricingModel) => boolean
): number {
  return models.reduce((count, model) => count + (predicate(model) ? 1 : 0), 0)
}

function isFilterOptionActive(
  value: FilterValue,
  optionValue: string,
  allValue: string
): boolean {
  if (Array.isArray(value)) {
    return optionValue === allValue
      ? value.length === 0
      : value.includes(optionValue)
  }
  return value === optionValue
}

function toSelectedValues(value: FilterValue, allValue: string): string[] {
  if (Array.isArray(value)) return value
  return value === allValue ? [] : [value]
}

function FilterChip(props: {
  option: FilterOption
  active: boolean
  onClick: () => void
}) {
  return (
    <Button
      type='button'
      variant={props.active ? 'secondary' : 'outline'}
      size='sm'
      onClick={props.onClick}
      aria-pressed={props.active}
      className='h-auto max-w-full gap-1.5 px-2 py-1 text-xs'
      title={props.option.label}
    >
      {props.option.icon && (
        <span className='shrink-0'>{props.option.icon}</span>
      )}
      <span className='truncate'>{props.option.label}</span>
      {(props.option.suffix || props.option.count != null) && (
        <span
          className={cn(
            'rounded-md px-1.5 py-0.5 text-[12px]',
            props.active
              ? 'bg-background text-foreground'
              : 'bg-muted text-muted-foreground'
          )}
        >
          {props.option.suffix ?? props.option.count}
        </span>
      )}
    </Button>
  )
}

function FilterSection(props: FilterSectionProps) {
  return (
    <Collapsible
      defaultOpen
      className='border-border/70 border-b pb-3 last:border-b-0'
    >
      <CollapsibleTrigger className='group flex w-full items-center justify-between py-2.5 text-left'>
        <span className='text-foreground text-sm font-semibold'>
          {props.title}
        </span>
        <ChevronDown className='text-muted-foreground size-4 transition-transform group-data-[panel-open]:rotate-180' />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div className='flex flex-wrap gap-1.5'>
          {props.options.map((option) => {
            const allValue = props.options[0]?.value ?? FILTER_ALL
            return (
              <FilterChip
                key={option.value}
                option={option}
                active={isFilterOptionActive(props.value, option.value, allValue)}
                onClick={() => props.onChange(option.value)}
              />
            )
          })}
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}

export const PricingSidebar = memo(function PricingSidebar(
  props: PricingSidebarProps
) {
  const { t } = useTranslation()
  const counts = useMemo(() => {
    const vendors = new Map<string, number>()
    const tags = new Map<string, number>()
    const endpoints = new Map<string, number>()
    for (const model of props.models) {
      if (model.vendor_name) {
        vendors.set(
          model.vendor_name,
          (vendors.get(model.vendor_name) ?? 0) + 1
        )
      }
      for (const tag of new Set(
        parseTags(model.tags).map((tag) => tag.toLowerCase())
      )) {
        tags.set(tag, (tags.get(tag) ?? 0) + 1)
      }
      for (const endpoint of new Set(model.supported_endpoint_types ?? [])) {
        endpoints.set(endpoint, (endpoints.get(endpoint) ?? 0) + 1)
      }
    }
    return { vendors, tags, endpoints }
  }, [props.models])
  const quotas = useMemo(() => {
    const models = filterByGroup(props.models, props.groupFilter ?? FILTER_ALL)
    const totals = { all: models.length, token: 0, request: 0, task: 0 }
    for (const model of models) {
      const type = getModelQuotaType(model, props.groupFilter ?? FILTER_ALL)
      if (type) totals[type]++
    }
    return totals
  }, [props.models, props.groupFilter])
  const groupOptions: FilterOption[] = [
    {
      value: FILTER_ALL,
      label: t('All Groups'),
    },
    ...(props.groups ?? []).map((group) => ({
      value: group,
      label: group,
      suffix: formatGroupRatio(props.groupRatios?.[group]),
    })),
  ]
  const quotaTypeLabels = getQuotaTypeLabels(t)
  const endpointTypeLabels = getEndpointTypeLabels(t)

  const unassignedCount = countBy(props.models, (model) => !model.vendor_name)
  const vendorOptions: FilterOption[] = [
    {
      value: FILTER_ALL,
      label: t('All Vendors'),
      count: props.models.length,
    },
    ...props.vendors
      .map((vendor) => ({
        value: vendor.name,
        label: vendor.name,
        count: counts.vendors.get(vendor.name) ?? 0,
        icon: vendor.icon ? getLobeIcon(vendor.icon, 14) : undefined,
      }))
      .filter((vendor) => vendor.count > 0),
    ...(unassignedCount > 0
      ? [
          {
            value: UNASSIGNED_VENDOR,
            label: t('Unassigned'),
            count: unassignedCount,
          },
        ]
      : []),
  ]

  const quotaOptions: FilterOption[] = [
    {
      value: QUOTA_TYPES.ALL,
      label: quotaTypeLabels[QUOTA_TYPES.ALL],
      count: quotas.all,
    },
    {
      value: QUOTA_TYPES.TOKEN,
      label: quotaTypeLabels[QUOTA_TYPES.TOKEN],
      count: quotas.token,
    },
    {
      value: QUOTA_TYPES.REQUEST,
      label: quotaTypeLabels[QUOTA_TYPES.REQUEST],
      count: quotas.request,
    },
    {
      value: QUOTA_TYPES.TASK,
      label: quotaTypeLabels[QUOTA_TYPES.TASK],
      count: quotas.task,
    },
  ]

  const tagOptions: FilterOption[] = [
    {
      value: FILTER_ALL,
      label: t('All Tags'),
      count: props.models.length,
    },
    ...props.tags.map((tag) => ({
      value: tag,
      label: tag,
      count: counts.tags.get(tag.toLowerCase()) ?? 0,
    })),
  ]

  const endpointCounts = new Map<string, number>()
  for (const model of props.models) {
    for (const endpointType of model.supported_endpoint_types ?? []) {
      endpointCounts.set(
        endpointType,
        (endpointCounts.get(endpointType) ?? 0) + 1
      )
    }
  }
  const knownEndpointTypes: string[] = Object.values(ENDPOINT_TYPES).filter(
    (value) => value !== ENDPOINT_TYPES.ALL
  )
  const orderedEndpointTypes = [
    ...knownEndpointTypes.filter((type) => endpointCounts.has(type)),
    ...[...endpointCounts.keys()].filter(
      (type) => !knownEndpointTypes.includes(type)
    ),
  ]
  const endpointOptions: FilterOption[] = [
    {
      value: ENDPOINT_TYPES.ALL,
      label: endpointTypeLabels[ENDPOINT_TYPES.ALL],
      count: props.models.length,
    },
    ...orderedEndpointTypes.map((type) => ({
      value: type,
      label:
        (endpointTypeLabels as Record<string, string>)[type] ?? type,
      count: endpointCounts.get(type),
    })),
  ]

  const activeFilters: { key: string; label: string; onRemove: () => void }[] =
    []
  for (const vendor of toSelectedValues(props.vendorFilter, FILTER_ALL)) {
    activeFilters.push({
      key: `vendor-${vendor}`,
      label: `${t('Vendor')}: ${
        vendor === UNASSIGNED_VENDOR ? t('Unassigned') : vendor
      }`,
      onRemove: () => props.onVendorChange(vendor),
    })
  }
  for (const tag of toSelectedValues(props.tagFilter, FILTER_ALL)) {
    activeFilters.push({
      key: `tag-${tag}`,
      label: `${t('Tag')}: ${tag}`,
      onRemove: () => props.onTagChange(tag),
    })
  }
  for (const quotaType of toSelectedValues(
    props.quotaTypeFilter,
    QUOTA_TYPES.ALL
  )) {
    activeFilters.push({
      key: `quotaType-${quotaType}`,
      label:
        (quotaTypeLabels as Record<string, string>)[quotaType] ?? quotaType,
      onRemove: () => props.onQuotaTypeChange(quotaType),
    })
  }
  for (const endpointType of toSelectedValues(
    props.endpointTypeFilter,
    ENDPOINT_TYPES.ALL
  )) {
    activeFilters.push({
      key: `endpointType-${endpointType}`,
      label:
        (endpointTypeLabels as Record<string, string>)[endpointType] ??
        endpointType,
      onRemove: () => props.onEndpointTypeChange(endpointType),
    })
  }

  return (
    <aside className={cn('bg-card rounded-xl border p-3', props.className)}>
      <div className='mb-2.5 flex items-center justify-between gap-2'>
        <div>
          <h2 className='text-foreground text-sm font-bold'>{t('Filter')}</h2>
          <p className='text-muted-foreground mt-1 text-xs'>
            {t('Refine models by provider, group, type, and tags.')}
          </p>
        </div>
        <div className='flex shrink-0 items-center gap-1'>
          {props.onApply && (
            <Button
              type='button'
              size='sm'
              onClick={props.onApply}
              disabled={props.applyDisabled}
              className='h-7 gap-1.5 px-2 text-xs'
            >
              <Play className='size-3.5' />
              {t('Apply Filters')}
            </Button>
          )}
          <Button
            type='button'
            variant='ghost'
            size='sm'
            onClick={props.onClearFilters}
            disabled={!props.hasActiveFilters}
            className='h-7 gap-1.5 px-2 text-xs'
          >
            <RotateCcw className='size-3.5' />
            {t('Reset')}
          </Button>
        </div>
      </div>

      {props.hasActiveFilters && (
        <div className='mb-3 space-y-1.5'>
          <Badge variant='secondary'>{t('Filters active')}</Badge>
          <div className='flex flex-wrap gap-1.5'>
            {activeFilters.map((filter) => (
              <button
                key={filter.key}
                type='button'
                onClick={filter.onRemove}
                className='border-foreground/30 bg-foreground/5 text-foreground inline-flex max-w-full items-center gap-1 rounded-md border px-2 py-0.5 text-xs font-medium'
                title={filter.label}
              >
                <span className='truncate'>{filter.label}</span>
                <X className='size-3 shrink-0' />
              </button>
            ))}
          </div>
        </div>
      )}

      <div className='space-y-1'>
        {(props.groups ?? []).length > 0 && (
          <FilterSection
            title={t('Groups')}
            value={props.groupFilter ?? FILTER_ALL}
            options={groupOptions}
            onChange={props.onGroupChange ?? (() => {})}
          />
        )}
        <FilterSection
          title={t('All Vendors')}
          value={props.vendorFilter}
          options={vendorOptions}
          onChange={props.onVendorChange}
        />
        <FilterSection
          title={t('Model Tags')}
          value={props.tagFilter}
          options={tagOptions}
          onChange={props.onTagChange}
        />
        <FilterSection
          title={t('Pricing Type')}
          value={props.quotaTypeFilter}
          options={quotaOptions}
          onChange={props.onQuotaTypeChange}
        />
        <FilterSection
          title={t('Endpoint Type')}
          value={props.endpointTypeFilter}
          options={endpointOptions}
          onChange={props.onEndpointTypeChange}
        />
      </div>
    </aside>
  )
})

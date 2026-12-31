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
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import { SUPPLY_BILLS_RANGE_PRESETS } from '../constants'
import { dayToUnix, utcDaysAgo } from '../format'
import { useSupplyUpstreams } from '../hooks'
import { BillsDeltasCard } from './bills-deltas-card'
import { BillsIssuesBanner } from './bills-issues-banner'
import { BillsOverviewCard } from './bills-overview-card'
import { BillsReadingsCard } from './bills-readings-card'

const ALL = 'all'

export function Bills() {
  const { t } = useTranslation()
  const upstreamsQuery = useSupplyUpstreams()
  const upstreams = useMemo(
    () => upstreamsQuery.data?.data ?? [],
    [upstreamsQuery.data]
  )

  const [upstreamFilter, setUpstreamFilter] = useState(ALL)
  const [fromDay, setFromDay] = useState(() => utcDaysAgo(6))
  const [toDay, setToDay] = useState(() => utcDaysAgo(0))

  const upstreamId = upstreamFilter === ALL ? undefined : Number(upstreamFilter)

  const upstreamItems = useMemo(
    () => [
      { value: ALL, label: t('All') },
      ...upstreams.map((upstream) => ({
        value: String(upstream.id),
        label: upstream.name,
      })),
    ],
    [upstreams, t]
  )
  const upstreamLabel =
    upstreamItems.find((item) => item.value === upstreamFilter)?.label ??
    t('All')

  const fromUnix = dayToUnix(fromDay)
  const toUnix = toDay ? dayToUnix(toDay, 1) : 0

  if (upstreamsQuery.isLoading) {
    return <LoadingState />
  }

  if (upstreamsQuery.isError) {
    return (
      <ErrorState
        onRetry={() => void upstreamsQuery.refetch()}
        description={t('Failed to load')}
      />
    )
  }

  const upstreamName = (id: number) => {
    const found = upstreams.find((upstream) => upstream.id === id)
    return found?.name ?? `#${id}`
  }

  const applyRange = (days: number) => {
    setFromDay(utcDaysAgo(days - 1))
    setToDay(utcDaysAgo(0))
  }

  return (
    <div className='flex flex-col gap-4'>
      <BillsIssuesBanner />
      <div className='flex flex-wrap items-end gap-2 rounded-lg border p-3'>
        <div className='space-y-1'>
          <Label htmlFor='bills-upstream'>{t('Upstream')}</Label>
          <Select
            items={upstreamItems}
            value={upstreamFilter}
            onValueChange={(value) => {
              if (value !== null) setUpstreamFilter(value)
            }}
          >
            <SelectTrigger id='bills-upstream' className='h-8 w-44'>
              <SelectValue>{upstreamLabel}</SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {upstreamItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>
        <div className='space-y-1'>
          <Label htmlFor='bills-from'>{t('From')}</Label>
          <Input
            id='bills-from'
            type='date'
            className='h-8 w-36'
            value={fromDay}
            onChange={(event) => setFromDay(event.target.value)}
          />
        </div>
        <div className='space-y-1'>
          <Label htmlFor='bills-to'>{t('To')}</Label>
          <Input
            id='bills-to'
            type='date'
            className='h-8 w-36'
            value={toDay}
            onChange={(event) => setToDay(event.target.value)}
          />
        </div>
        <div className='flex flex-wrap gap-2'>
          {SUPPLY_BILLS_RANGE_PRESETS.map((preset) => (
            <Button
              key={preset.value}
              variant='outline'
              size='sm'
              onClick={() => applyRange(Number(preset.value))}
            >
              {t(preset.labelKey)}
            </Button>
          ))}
        </div>
      </div>

      <BillsOverviewCard
        upstreamId={upstreamId}
        fromDay={fromDay}
        toDay={toDay}
      />
      <BillsDeltasCard
        key={`deltas-${upstreamFilter}-${fromUnix}-${toUnix}`}
        upstreamId={upstreamId}
        upstreamName={upstreamName}
        fromUnix={fromUnix}
        toUnix={toUnix}
      />
      <BillsReadingsCard
        key={`readings-${upstreamFilter}`}
        upstreamId={upstreamId}
        upstreamName={upstreamName}
      />
    </div>
  )
}

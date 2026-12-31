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

import { StaticDataTable } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { formatNumber } from '@/lib/format'

import { SUPPLY_SUMMARY_GROUPS } from '../constants'
import { useSupplyUsageSummary } from '../hooks'
import type { UsageSummaryItem } from '../types'

type BillsOverviewCardProps = {
  upstreamId: number | undefined
  fromDay: string
  toDay: string
}

function getItemLabel(
  item: UsageSummaryItem,
  groupBy: string,
  translate: (key: string) => string
): string {
  if (item.label) return item.label
  if (groupBy === 'supplier' && item.key === '0') return translate('Unassigned')
  return item.key ? `#${item.key}` : '-'
}

export function BillsOverviewCard(props: BillsOverviewCardProps) {
  const { t } = useTranslation()
  const [groupBy, setGroupBy] = useState('day')

  const params = useMemo(
    () => ({
      group_by: groupBy,
      from: props.fromDay || undefined,
      to: props.toDay || undefined,
      upstream_id: props.upstreamId,
    }),
    [groupBy, props.fromDay, props.toDay, props.upstreamId]
  )

  const query = useSupplyUsageSummary(params)
  const summary = query.data?.data
  const items = summary?.items ?? []

  const groupItems = useMemo(
    () =>
      SUPPLY_SUMMARY_GROUPS.map((group) => ({
        value: group.value,
        label: t(group.labelKey),
      })),
    [t]
  )
  const groupLabel =
    groupItems.find((item) => item.value === groupBy)?.label ?? t('By Day')

  let emptyContent = t('No data')
  if (query.isLoading) emptyContent = t('Loading...')
  else if (query.isError) emptyContent = t('Failed to load')

  const isDay = groupBy === 'day'
  const totalReadings = items.reduce((sum, item) => sum + item.readings, 0)

  return (
    <Card>
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <CardTitle>{t('Usage Summary')}</CardTitle>
        <div className='flex flex-wrap items-center gap-2'>
          <Select
            items={groupItems}
            value={groupBy}
            onValueChange={(value) => {
              if (value !== null) setGroupBy(value)
            }}
          >
            <SelectTrigger className='h-8 w-36'>
              <SelectValue>{groupLabel}</SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {groupItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <Button
            variant='outline'
            size='sm'
            onClick={() => void query.refetch()}
          >
            {t('Refresh')}
          </Button>
        </div>
      </CardHeader>
      <CardContent className='space-y-3'>
        <div className='grid grid-cols-2 gap-3 md:grid-cols-4'>
          <SummaryStat
            label={t('Delta Units')}
            value={formatNumber(summary?.delta_units ?? 0)}
          />
          <SummaryStat
            label={t('Delta Micro')}
            value={formatNumber(summary?.delta_micro ?? 0)}
          />
          <SummaryStat label={t('USD')} value={summary?.usd ?? '0.000000'} />
          <SummaryStat
            label={t('Readings')}
            value={formatNumber(totalReadings)}
          />
        </div>

        <StaticDataTable
          data={items}
          getRowKey={(item) => item.key}
          emptyClassName='text-muted-foreground py-8'
          emptyContent={emptyContent}
          columns={[
            {
              id: 'label',
              header: t('Label'),
              cell: (item) => {
                const label = getItemLabel(item, groupBy, t)
                if (isDay) return label
                if (groupBy === 'supplier' && item.key === '0') {
                  return (
                    <StatusBadge
                      label={label}
                      variant='neutral'
                      copyable={false}
                    />
                  )
                }
                const numericKey = Number(item.key)
                if (Number.isInteger(numericKey) && numericKey > 0) {
                  return (
                    <span className='flex items-center gap-2'>
                      <span>{label}</span>
                      <TableId value={numericKey} />
                    </span>
                  )
                }
                return label
              },
            },
            {
              id: 'delta_units',
              header: t('Delta Units'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (item) => formatNumber(item.delta_units),
            },
            {
              id: 'delta_micro',
              header: t('Delta Micro'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (item) => formatNumber(item.delta_micro),
            },
            {
              id: 'usd',
              header: t('USD'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (item) => item.usd,
            },
            {
              id: 'readings',
              header: t('Readings'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (item) => formatNumber(item.readings),
            },
          ]}
        />
      </CardContent>
    </Card>
  )
}

function SummaryStat(props: { label: string; value: string }) {
  return (
    <div className='rounded-lg border px-3 py-2'>
      <div className='text-muted-foreground text-xs'>{props.label}</div>
      <div className='text-lg font-medium tabular-nums'>{props.value}</div>
    </div>
  )
}

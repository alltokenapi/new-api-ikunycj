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
import { formatNumber, formatTimestamp } from '@/lib/format'

import { SUPPLY_PAGE_SIZE, SUPPLY_READING_ISSUE_CONFIG } from '../constants'
import { formatMicroUSD, resolveBadgeConfig } from '../format'
import { useSupplyUsageReadings } from '../hooks'
import { SupplyPagination } from './supply-pagination'

type BillsReadingsCardProps = {
  upstreamId: number | undefined
  upstreamName: (id: number) => string
}

export function BillsReadingsCard(props: BillsReadingsCardProps) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)

  const params = useMemo(
    () => ({
      upstream_id: props.upstreamId,
      p: page,
      page_size: SUPPLY_PAGE_SIZE,
    }),
    [props.upstreamId, page]
  )

  const query = useSupplyUsageReadings(params)
  const readings = query.data?.data?.items ?? []
  const total = query.data?.data?.total ?? 0

  let emptyContent = t('No data')
  if (query.isLoading) emptyContent = t('Loading...')
  else if (query.isError) emptyContent = t('Failed to load')

  return (
    <Card>
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <CardTitle>{t('Readings')}</CardTitle>
        <Button
          variant='outline'
          size='sm'
          onClick={() => {
            setPage(1)
            void query.refetch()
          }}
        >
          {t('Refresh')}
        </Button>
      </CardHeader>
      <CardContent className='space-y-3'>
        <StaticDataTable
          data={readings}
          getRowKey={(reading) => reading.id}
          emptyClassName='text-muted-foreground py-8'
          emptyContent={emptyContent}
          columns={[
            {
              id: 'observed_at',
              header: t('Observed At'),
              cell: (reading) => formatTimestamp(reading.observed_at),
            },
            {
              id: 'upstream',
              header: t('Upstream'),
              cell: (reading) => props.upstreamName(reading.upstream_id),
            },
            {
              id: 'binding',
              header: t('Binding'),
              cell: (reading) => <TableId value={reading.binding_id} />,
            },
            {
              id: 'raw_units',
              header: t('Raw Units'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (reading) => formatNumber(reading.raw_units),
            },
            {
              id: 'per_unit',
              header: t('Per Unit'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (reading) => formatNumber(reading.per_unit),
            },
            {
              id: 'delta_units',
              header: t('Delta Units'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (reading) => formatNumber(reading.delta_units),
            },
            {
              id: 'delta_micro',
              header: t('Delta (USD)'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (reading) => `$${formatMicroUSD(reading.delta_micro)}`,
            },
            {
              id: 'issue',
              header: t('Kind'),
              cell: (reading) => {
                if (!reading.issue) return '-'
                const cfg = resolveBadgeConfig(
                  SUPPLY_READING_ISSUE_CONFIG,
                  reading.issue
                )
                return (
                  <StatusBadge
                    label={t(cfg.labelKey)}
                    variant={cfg.variant}
                    copyable={false}
                  />
                )
              },
            },
          ]}
        />
        {total > 0 ? (
          <SupplyPagination
            page={page}
            total={total}
            pageSize={SUPPLY_PAGE_SIZE}
            onPageChange={setPage}
          />
        ) : null}
      </CardContent>
    </Card>
  )
}

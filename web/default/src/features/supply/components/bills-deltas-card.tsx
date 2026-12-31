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

import { SUPPLY_PAGE_SIZE } from '../constants'
import { formatMicroUSD } from '../format'
import { useSupplyUsageDeltas } from '../hooks'
import type { SupplyUsageDelta } from '../types'
import { SupplyPagination } from './supply-pagination'

type BillsDeltasCardProps = {
  upstreamId: number | undefined
  upstreamName: (id: number) => string
  fromUnix: number
  toUnix: number
}

export function BillsDeltasCard(props: BillsDeltasCardProps) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)

  const params = useMemo(
    () => ({
      upstream_id: props.upstreamId,
      from: props.fromUnix > 0 ? props.fromUnix : undefined,
      to: props.toUnix > 0 ? props.toUnix : undefined,
      p: page,
      page_size: SUPPLY_PAGE_SIZE,
    }),
    [props.upstreamId, props.fromUnix, props.toUnix, page]
  )

  const query = useSupplyUsageDeltas(params)
  const deltas = query.data?.data?.items ?? []
  const total = query.data?.data?.total ?? 0

  let emptyContent = t('No data')
  if (query.isLoading) emptyContent = t('Loading...')
  else if (query.isError) emptyContent = t('Failed to load')

  return (
    <Card>
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <CardTitle>{t('Incremental Deltas')}</CardTitle>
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
          data={deltas}
          getRowKey={(delta) => delta.id}
          emptyClassName='text-muted-foreground py-8'
          emptyContent={emptyContent}
          columns={[
            {
              id: 'upstream',
              header: t('Upstream'),
              cell: (delta) => props.upstreamName(delta.upstream_id),
            },
            {
              id: 'binding',
              header: t('Binding'),
              cell: (delta) => <TableId value={delta.binding_id} />,
            },
            {
              id: 'supplier',
              header: t('Supplier'),
              cell: (delta) =>
                delta.supplier_user_id > 0 ? (
                  <TableId value={delta.supplier_user_id} />
                ) : (
                  '-'
                ),
            },
            {
              id: 'period',
              header: t('Period'),
              cell: (delta) =>
                `${formatTimestamp(delta.period_start)} ~ ${formatTimestamp(delta.period_end)}`,
            },
            {
              id: 'from_to',
              header: t('From Units / To Units'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (delta) =>
                `${formatNumber(delta.from_units)} → ${formatNumber(delta.to_units)}`,
            },
            {
              id: 'delta_units',
              header: t('Delta Units'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (delta) => formatNumber(delta.delta_units),
            },
            {
              id: 'per_unit',
              header: t('Per Unit'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (delta) => formatNumber(delta.per_unit),
            },
            {
              id: 'delta_micro',
              header: t('Delta (USD)'),
              className: 'text-right',
              cellClassName: 'text-right tabular-nums',
              cell: (delta) => `$${formatMicroUSD(delta.delta_micro)}`,
            },
            {
              id: 'confirmed',
              header: t('Status'),
              cell: (delta: SupplyUsageDelta) => (
                <StatusBadge
                  label={delta.confirmed > 0 ? t('Confirmed') : t('Pending')}
                  variant={delta.confirmed > 0 ? 'success' : 'warning'}
                  copyable={false}
                />
              ),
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

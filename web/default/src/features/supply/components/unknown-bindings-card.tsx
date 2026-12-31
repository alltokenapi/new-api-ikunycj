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
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StaticDataTable } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatTimestamp } from '@/lib/format'

import { reconcileSupplyBinding } from '../api'
import { SUPPLY_PHASE_CONFIG, SUPPLY_PAGE_SIZE } from '../constants'
import { getErrorMessage, resolveBadgeConfig } from '../format'
import { supplyQueryKeys, useSupplyUnknownBindings } from '../hooks'
import type { SupplyBinding } from '../types'
import { SupplyPagination } from './supply-pagination'

type UnknownBindingsCardProps = {
  upstreamName: (id: number) => string
}

export function UnknownBindingsCard(props: UnknownBindingsCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [reconcilingId, setReconcilingId] = useState<number | null>(null)

  const query = useSupplyUnknownBindings(page)
  const bindings = query.data?.data?.items ?? []
  const total = query.data?.data?.total ?? 0

  const handleReconcile = async (binding: SupplyBinding) => {
    setReconcilingId(binding.id)
    try {
      const res = await reconcileSupplyBinding(binding.id)
      if (res.success) {
        toast.success(t('Binding reconciled'))
        await queryClient.invalidateQueries({
          queryKey: supplyQueryKeys.all,
        })
      } else {
        toast.error(res.message || t('Operation failed'))
      }
    } catch (error) {
      toast.error(getErrorMessage(error, t('Operation failed')))
    } finally {
      setReconcilingId(null)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Unknown Bindings')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-3'>
        <StaticDataTable
          data={bindings}
          getRowKey={(binding) => binding.id}
          emptyClassName='text-muted-foreground py-8'
          emptyContent={query.isLoading ? t('Loading...') : t('No data')}
          columns={[
            {
              id: 'id',
              header: t('ID'),
              cell: (binding) => <TableId value={binding.id} />,
            },
            {
              id: 'upstream',
              header: t('Upstream'),
              cell: (binding) => props.upstreamName(binding.upstream_id),
            },
            {
              id: 'remote',
              header: t('Remote Name'),
              cell: (binding) => binding.remote_name || '-',
            },
            {
              id: 'remote-id',
              header: t('Remote ID'),
              cell: (binding) => <TableId value={binding.remote_id} />,
            },
            {
              id: 'phase',
              header: t('Phase'),
              cell: (binding) => {
                const cfg = resolveBadgeConfig(
                  SUPPLY_PHASE_CONFIG,
                  binding.phase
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
            {
              id: 'created',
              header: t('Created At'),
              cell: (binding) => formatTimestamp(binding.created_at),
            },
            {
              id: 'actions',
              header: t('Actions'),
              className: 'text-right',
              cellClassName: 'text-right',
              cell: (binding) => (
                <Button
                  size='sm'
                  variant='outline'
                  disabled={reconcilingId === binding.id}
                  onClick={() => void handleReconcile(binding)}
                >
                  {reconcilingId === binding.id
                    ? t('Loading...')
                    : t('Reconcile')}
                </Button>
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

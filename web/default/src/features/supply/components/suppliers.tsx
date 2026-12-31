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
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatTimestamp } from '@/lib/format'

import { assignSupplyBindingSupplier, deleteSupplySupplier } from '../api'
import { SUPPLY_PAGE_SIZE, SUPPLY_PHASE_CONFIG } from '../constants'
import { getErrorMessage, resolveBadgeConfig } from '../format'
import {
  supplyQueryKeys,
  useSupplyBindings,
  useSupplySuppliers,
  useSupplyUpstreams,
} from '../hooks'
import type { SupplyBinding, SupplySupplier } from '../types'
import { SupplierDialog } from './supplier-dialog'
import { SupplyPagination } from './supply-pagination'

const USER_STATUS_VARIANT: Record<number, 'success' | 'neutral' | 'danger'> = {
  1: 'success',
  2: 'neutral',
  [-1]: 'danger',
}

export function Suppliers() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const suppliersQuery = useSupplySuppliers()
  const upstreamsQuery = useSupplyUpstreams()
  const suppliers = useMemo(
    () => suppliersQuery.data?.data ?? [],
    [suppliersQuery.data]
  )
  const upstreams = useMemo(
    () => upstreamsQuery.data?.data ?? [],
    [upstreamsQuery.data]
  )

  const [selectedUserId, setSelectedUserId] = useState<number | null>(null)
  const [dialogTarget, setDialogTarget] = useState<
    { mode: 'create' } | { mode: 'edit'; supplier: SupplySupplier } | null
  >(null)
  const [deleteTarget, setDeleteTarget] = useState<SupplySupplier | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [bindingPage, setBindingPage] = useState(1)
  const [unassigningId, setUnassigningId] = useState<number | null>(null)

  const bindingParams = useMemo(
    () => ({
      supplier_user_id: selectedUserId ?? undefined,
      p: bindingPage,
      page_size: SUPPLY_PAGE_SIZE,
    }),
    [selectedUserId, bindingPage]
  )
  const bindingsQuery = useSupplyBindings(bindingParams)
  const bindings = bindingsQuery.data?.data?.items ?? []
  const bindingsTotal = bindingsQuery.data?.data?.total ?? 0

  const upstreamName = (id: number) => {
    const found = upstreams.find((upstream) => upstream.id === id)
    return found?.name ?? `#${id}`
  }

  const supplierLabel = (supplier: SupplySupplier) => {
    if (supplier.username) {
      return supplier.display_name
        ? `${supplier.display_name} (${supplier.username})`
        : supplier.username
    }
    return `#${supplier.user_id}`
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      const res = await deleteSupplySupplier(deleteTarget.user_id)
      if (res.success) {
        toast.success(t('Supplier deleted'))
        await queryClient.invalidateQueries({
          queryKey: supplyQueryKeys.all,
        })
        if (selectedUserId === deleteTarget.user_id) {
          setSelectedUserId(null)
        }
        setDeleteTarget(null)
      } else {
        toast.error(res.message || t('Operation failed'))
      }
    } catch (error) {
      toast.error(getErrorMessage(error, t('Operation failed')))
    } finally {
      setDeleting(false)
    }
  }

  const handleUnassign = async (binding: SupplyBinding) => {
    setUnassigningId(binding.id)
    try {
      const res = await assignSupplyBindingSupplier(binding.id, 0)
      if (res.success) {
        toast.success(t('Binding unassigned'))
        await queryClient.invalidateQueries({
          queryKey: supplyQueryKeys.all,
        })
      } else {
        toast.error(res.message || t('Operation failed'))
      }
    } catch (error) {
      toast.error(getErrorMessage(error, t('Operation failed')))
    } finally {
      setUnassigningId(null)
    }
  }

  if (suppliersQuery.isLoading) {
    return <LoadingState />
  }

  if (suppliersQuery.isError) {
    return (
      <ErrorState
        onRetry={() => void suppliersQuery.refetch()}
        description={t('Failed to load')}
      />
    )
  }

  const selectedSupplier = suppliers.find(
    (supplier) => supplier.user_id === selectedUserId
  )

  return (
    <div className='flex flex-col gap-4'>
      <Card>
        <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
          <CardTitle>{t('Suppliers')}</CardTitle>
          <div className='flex flex-wrap items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              onClick={() => void suppliersQuery.refetch()}
            >
              {t('Refresh')}
            </Button>
            <Button
              size='sm'
              onClick={() => setDialogTarget({ mode: 'create' })}
            >
              {t('Add Supplier')}
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          <StaticDataTable
            data={suppliers}
            getRowKey={(supplier) => supplier.id}
            emptyClassName='text-muted-foreground py-8'
            emptyContent={t('No suppliers')}
            columns={[
              {
                id: 'user',
                header: t('User'),
                cell: (supplier) => (
                  <span className='flex flex-wrap items-center gap-2'>
                    <span>{supplierLabel(supplier)}</span>
                    <TableId value={supplier.user_id} />
                  </span>
                ),
              },
              {
                id: 'status',
                header: t('Status'),
                cell: (supplier) => {
                  const status = supplier.user_status ?? 1
                  let label = t('Enabled')
                  if (status === 2) label = t('Disabled')
                  else if (status === -1) label = t('Deleted')
                  return (
                    <StatusBadge
                      label={label}
                      variant={USER_STATUS_VARIANT[status] ?? 'neutral'}
                      copyable={false}
                    />
                  )
                },
              },
              {
                id: 'remark',
                header: t('Remark'),
                cell: (supplier) => supplier.remark || '-',
              },
              {
                id: 'created',
                header: t('Created At'),
                cell: (supplier) => formatTimestamp(supplier.created_at),
              },
              {
                id: 'actions',
                header: t('Actions'),
                className: 'text-right',
                cellClassName: 'text-right',
                cell: (supplier) => (
                  <div className='flex justify-end gap-2'>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => {
                        setSelectedUserId(supplier.user_id)
                        setBindingPage(1)
                      }}
                    >
                      {t('Bindings')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() =>
                        setDialogTarget({ mode: 'edit', supplier })
                      }
                    >
                      {t('Edit')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => setDeleteTarget(supplier)}
                    >
                      {t('Delete')}
                    </Button>
                  </div>
                ),
              },
            ]}
          />
        </CardContent>
      </Card>

      {selectedUserId !== null ? (
        <Card>
          <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
            <CardTitle>
              {t('Bindings')}
              {selectedSupplier ? ` · ${supplierLabel(selectedSupplier)}` : ''}
            </CardTitle>
            <div className='flex flex-wrap items-center gap-2'>
              <Button
                variant='outline'
                size='sm'
                onClick={() => {
                  setSelectedUserId(null)
                  setBindingPage(1)
                }}
              >
                {t('Close')}
              </Button>
              <Button
                variant='outline'
                size='sm'
                onClick={() => void bindingsQuery.refetch()}
              >
                {t('Refresh')}
              </Button>
            </div>
          </CardHeader>
          <CardContent className='space-y-3'>
            <StaticDataTable
              data={bindings}
              getRowKey={(binding) => binding.id}
              emptyClassName='text-muted-foreground py-8'
              emptyContent={
                bindingsQuery.isLoading ? t('Loading...') : t('No bindings')
              }
              columns={[
                {
                  id: 'id',
                  header: t('ID'),
                  cell: (binding) => <TableId value={binding.id} />,
                },
                {
                  id: 'upstream',
                  header: t('Upstream'),
                  cell: (binding) => upstreamName(binding.upstream_id),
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
                  id: 'actions',
                  header: t('Actions'),
                  className: 'text-right',
                  cellClassName: 'text-right',
                  cell: (binding) => (
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={unassigningId === binding.id}
                      onClick={() => void handleUnassign(binding)}
                    >
                      {t('Unassign')}
                    </Button>
                  ),
                },
              ]}
            />
            {bindingsTotal > 0 ? (
              <SupplyPagination
                page={bindingPage}
                total={bindingsTotal}
                pageSize={SUPPLY_PAGE_SIZE}
                onPageChange={setBindingPage}
              />
            ) : null}
          </CardContent>
        </Card>
      ) : null}

      {dialogTarget ? (
        <SupplierDialog
          key={
            dialogTarget.mode === 'edit'
              ? `edit-${dialogTarget.supplier.user_id}`
              : 'create'
          }
          supplier={
            dialogTarget.mode === 'edit' ? dialogTarget.supplier : undefined
          }
          onClose={() => setDialogTarget(null)}
        />
      ) : null}

      {deleteTarget ? (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open && !deleting) setDeleteTarget(null)
          }}
          title={t('Delete Supplier?')}
          desc={
            <>
              {t('This removes the supplier mark for')}{' '}
              <span className='font-semibold'>
                {supplierLabel(deleteTarget)}
              </span>
              {t('. Bindings are not deleted; unassign them first if needed.')}
            </>
          }
          confirmText={deleting ? t('Deleting...') : t('Delete')}
          destructive
          isLoading={deleting}
          handleConfirm={() => void handleDelete()}
        />
      ) : null}
    </div>
  )
}

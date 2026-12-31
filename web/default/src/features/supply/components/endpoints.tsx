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
import { useQuery, useQueryClient } from '@tanstack/react-query'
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
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { formatNumber, formatTimestamp } from '@/lib/format'

import {
  deleteSupplyUpstream,
  getSupplyUpstreamCatalog,
  syncSupplyUpstream,
  testSupplyUpstream,
} from '../api'
import {
  SUPPLY_LAST_SYNC_STATE_CONFIG,
  SUPPLY_PAGE_SIZE,
  SUPPLY_SYNC_KIND_OPTIONS,
  SUPPLY_SYNC_STATE_CONFIG,
  SUPPLY_SYNC_TRIGGER_CONFIG,
  SUPPLY_UPSTREAM_MODE_CONFIG,
} from '../constants'
import {
  getChannelStatusBadge,
  getChannelTypeLabel,
  getErrorMessage,
  resolveBadgeConfig,
} from '../format'
import {
  supplyQueryKeys,
  useSupplySyncJobs,
  useSupplyUpstreams,
} from '../hooks'
import type {
  SupplyCatalogChannel,
  SupplySyncJob,
  SupplyUpstream,
} from '../types'
import { SupplyPagination } from './supply-pagination'
import { UpstreamDialog } from './upstream-dialog'

const ALL = 'all'
const SYNC_STATE_FILTERS = [
  { value: 'pending', labelKey: 'Pending' },
  { value: 'running', labelKey: 'Running' },
  { value: 'succeeded', labelKey: 'Succeeded' },
  { value: 'failed', labelKey: 'Failed' },
] as const

function roleLabel(role: number, translate: (key: string) => string): string {
  if (role === 100) return translate('Root')
  if (role === 10) return translate('Admin')
  if (role === 1) return translate('User')
  return role > 0 ? `#${role}` : '-'
}

function parseJobSummary(
  summary: string,
  translate: (key: string) => string
): string {
  if (!summary) return '-'
  try {
    const parsed = JSON.parse(summary) as Record<string, number>
    const parts: string[] = []
    if (typeof parsed.channels === 'number') {
      parts.push(`${translate('Channels')}: ${parsed.channels}`)
    }
    if (typeof parsed.bindings === 'number') {
      parts.push(`${translate('Bindings')}: ${parsed.bindings}`)
    }
    if (typeof parsed.deltas === 'number') {
      parts.push(`${translate('Deltas')}: ${parsed.deltas}`)
    }
    if (typeof parsed.issues === 'number') {
      parts.push(`${translate('Issues')}: ${parsed.issues}`)
    }
    if (typeof parsed.warnings === 'number') {
      parts.push(`${translate('Warnings')}: ${parsed.warnings}`)
    }
    return parts.length > 0 ? parts.join(' · ') : summary
  } catch {
    return summary
  }
}

export function Endpoints() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const upstreamsQuery = useSupplyUpstreams()
  const upstreams = useMemo(
    () => upstreamsQuery.data?.data ?? [],
    [upstreamsQuery.data]
  )

  const [dialogTarget, setDialogTarget] = useState<
    { mode: 'create' } | { mode: 'edit'; upstream: SupplyUpstream } | null
  >(null)
  const [deleteTarget, setDeleteTarget] = useState<SupplyUpstream | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [testingId, setTestingId] = useState<number | null>(null)
  const [syncingId, setSyncingId] = useState<number | null>(null)
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [jobUpstreamFilter, setJobUpstreamFilter] = useState<string>(ALL)
  const [jobStateFilter, setJobStateFilter] = useState<string>(ALL)
  const [jobPage, setJobPage] = useState(1)

  const upstreamName = (id: number) => {
    const found = upstreams.find((upstream) => upstream.id === id)
    return found?.name ?? `#${id}`
  }

  const catalogQuery = useQuery({
    queryKey: supplyQueryKeys.catalog(selectedId ?? 0),
    queryFn: () => getSupplyUpstreamCatalog(selectedId ?? 0),
    enabled: selectedId !== null,
  })

  const jobParams = useMemo(
    () => ({
      upstream_id:
        jobUpstreamFilter === ALL ? undefined : Number(jobUpstreamFilter),
      state: jobStateFilter === ALL ? undefined : jobStateFilter,
      p: jobPage,
      page_size: SUPPLY_PAGE_SIZE,
    }),
    [jobUpstreamFilter, jobStateFilter, jobPage]
  )
  const jobsQuery = useSupplySyncJobs(jobParams)
  const jobs = jobsQuery.data?.data?.items ?? []
  const jobsTotal = jobsQuery.data?.data?.total ?? 0

  const encryptReady =
    upstreams.length > 0 ? upstreams[0].encrypt_ready : undefined

  const handleTest = async (upstream: SupplyUpstream) => {
    setTestingId(upstream.id)
    try {
      const res = await testSupplyUpstream(upstream.id)
      if (res.success && res.data) {
        const info = res.data
        toast.success(
          t('Connected: {{username}} ({{role}}), quota_per_unit {{perUnit}}', {
            username: info.remote_username || `#${info.remote_user_id}`,
            role: roleLabel(info.remote_role, t),
            perUnit: info.quota_per_unit,
          })
        )
      } else {
        toast.error(res.message || t('Test failed'))
      }
    } catch (error) {
      toast.error(getErrorMessage(error, t('Test failed')))
    } finally {
      setTestingId(null)
    }
  }

  const handleSync = async (upstream: SupplyUpstream) => {
    setSyncingId(upstream.id)
    try {
      const res = await syncSupplyUpstream(upstream.id, 'all')
      if (res.success && res.data) {
        toast.success(`${t('Sync job created')} #${res.data.job_id}`)
        await queryClient.invalidateQueries({
          queryKey: supplyQueryKeys.syncJobs(jobParams),
        })
      } else {
        toast.error(res.message || t('Operation failed'))
      }
    } catch (error) {
      toast.error(getErrorMessage(error, t('Operation failed')))
    } finally {
      setSyncingId(null)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      const res = await deleteSupplyUpstream(deleteTarget.id)
      if (res.success) {
        toast.success(t('Upstream deleted'))
        await queryClient.invalidateQueries({ queryKey: supplyQueryKeys.all })
        if (selectedId === deleteTarget.id) setSelectedId(null)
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

  const selectedUpstream = upstreams.find((u) => u.id === selectedId)
  const catalog = catalogQuery.data?.data
  const channels: SupplyCatalogChannel[] = catalog?.channels ?? []
  const groups = catalog?.groups ?? []
  const models = catalog?.models ?? []

  const upstreamFilterItems = [
    { value: ALL, label: t('All Upstreams') },
    ...upstreams.map((upstream) => ({
      value: String(upstream.id),
      label: upstream.name,
    })),
  ]
  const upstreamFilterLabel =
    upstreamFilterItems.find((item) => item.value === jobUpstreamFilter)
      ?.label ?? t('All Upstreams')

  const stateFilterItems = [
    { value: ALL, label: t('All') },
    ...SYNC_STATE_FILTERS.map((state) => ({
      value: state.value,
      label: t(state.labelKey),
    })),
  ]
  const stateFilterLabel =
    stateFilterItems.find((item) => item.value === jobStateFilter)?.label ??
    t('All')

  return (
    <div className='flex flex-col gap-4'>
      <Card>
        <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
          <CardTitle>{t('Upstreams')}</CardTitle>
          <div className='flex flex-wrap items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              onClick={() => void upstreamsQuery.refetch()}
            >
              {t('Refresh')}
            </Button>
            <Button
              size='sm'
              onClick={() => setDialogTarget({ mode: 'create' })}
            >
              {t('Add Upstream')}
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          <StaticDataTable
            data={upstreams}
            getRowKey={(upstream) => upstream.id}
            emptyClassName='text-muted-foreground py-8'
            emptyContent={t('No upstreams')}
            columns={[
              {
                id: 'name',
                header: t('Name'),
                cell: (upstream) => (
                  <div className='space-y-0.5'>
                    <div className='flex items-center gap-2 font-medium'>
                      <span>{upstream.name}</span>
                      <TableId value={upstream.id} />
                    </div>
                    <div className='text-muted-foreground max-w-72 truncate text-xs'>
                      {upstream.endpoint}
                    </div>
                  </div>
                ),
              },
              {
                id: 'mode',
                header: t('Mode'),
                cell: (upstream) => {
                  const cfg = resolveBadgeConfig(
                    SUPPLY_UPSTREAM_MODE_CONFIG,
                    upstream.mode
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
                id: 'token',
                header: t('Token'),
                cell: (upstream) =>
                  upstream.token_hint ? `••••${upstream.token_hint}` : '-',
              },
              {
                id: 'remote',
                header: t('Remote User'),
                cell: (upstream) =>
                  upstream.remote_username
                    ? `${upstream.remote_username} (${roleLabel(upstream.remote_role, t)})`
                    : '-',
              },
              {
                id: 'quota',
                header: t('Quota Per Unit'),
                className: 'text-right',
                cellClassName: 'text-right font-mono',
                cell: (upstream) => formatNumber(upstream.quota_per_unit),
              },
              {
                id: 'bindings',
                header: t('Bindings'),
                className: 'text-right',
                cellClassName: 'text-right',
                cell: (upstream) => upstream.binding_count,
              },
              {
                id: 'issues',
                header: t('Open Issues'),
                cell: (upstream) =>
                  upstream.open_issues > 0 ? (
                    <StatusBadge
                      label={String(upstream.open_issues)}
                      variant='warning'
                      copyable={false}
                    />
                  ) : (
                    '-'
                  ),
              },
              {
                id: 'sync',
                header: t('Last Sync'),
                cell: (upstream) => {
                  if (!upstream.last_sync_state && !upstream.last_sync_at) {
                    return (
                      <span className='text-muted-foreground text-xs'>
                        {t('Never synced')}
                      </span>
                    )
                  }
                  const cfg = resolveBadgeConfig(
                    SUPPLY_LAST_SYNC_STATE_CONFIG,
                    upstream.last_sync_state
                  )
                  return (
                    <div className='space-y-1'>
                      <div className='flex items-center gap-2'>
                        <span className='text-xs'>
                          {formatTimestamp(upstream.last_sync_at)}
                        </span>
                        <StatusBadge
                          label={t(cfg.labelKey)}
                          variant={cfg.variant}
                          copyable={false}
                        />
                      </div>
                      {upstream.last_error ? (
                        <div
                          className='text-destructive max-w-56 truncate text-xs'
                          title={upstream.last_error}
                        >
                          {upstream.last_error}
                        </div>
                      ) : null}
                      {upstream.consecutive_failures > 0 ? (
                        <div className='text-destructive text-xs'>
                          {t('Consecutive Failures')}:{' '}
                          {upstream.consecutive_failures}
                        </div>
                      ) : null}
                    </div>
                  )
                },
              },
              {
                id: 'actions',
                header: t('Actions'),
                className: 'text-right',
                cellClassName: 'text-right',
                cell: (upstream) => (
                  <div className='flex flex-wrap justify-end gap-2'>
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={testingId === upstream.id}
                      onClick={() => void handleTest(upstream)}
                    >
                      {testingId === upstream.id ? t('Testing...') : t('Test')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={syncingId === upstream.id}
                      onClick={() => void handleSync(upstream)}
                    >
                      {t('Sync Now')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() =>
                        setSelectedId(
                          selectedId === upstream.id ? null : upstream.id
                        )
                      }
                    >
                      {t('Catalog')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() =>
                        setDialogTarget({ mode: 'edit', upstream })
                      }
                    >
                      {t('Edit')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => setDeleteTarget(upstream)}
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

      {selectedId !== null ? (
        <Card>
          <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
            <CardTitle>
              {t('Catalog')}
              {selectedUpstream ? ` · ${selectedUpstream.name}` : ''}
            </CardTitle>
            <div className='flex flex-wrap items-center gap-2'>
              <Button
                variant='outline'
                size='sm'
                onClick={() => setSelectedId(null)}
              >
                {t('Close')}
              </Button>
              <Button
                variant='outline'
                size='sm'
                onClick={() => void catalogQuery.refetch()}
              >
                {t('Refresh')}
              </Button>
            </div>
          </CardHeader>
          <CardContent className='space-y-4'>
            {catalogQuery.isError ? (
              <div className='text-destructive text-sm'>
                {t('Failed to load')}
              </div>
            ) : (
              <>
                <div className='text-muted-foreground flex flex-wrap gap-4 text-sm'>
                  <span>
                    {t('Groups')}: {groups.length}
                  </span>
                  <span>
                    {t('Models')}: {models.length}
                  </span>
                  <span>
                    {t('Channels')}: {channels.length}
                  </span>
                  <span>
                    {t('Unbound')}: {catalog?.unbound_count ?? 0}
                  </span>
                </div>
                <StaticDataTable
                  data={channels}
                  getRowKey={(channel) => channel.remote_id}
                  emptyClassName='text-muted-foreground py-8'
                  emptyContent={
                    catalogQuery.isLoading ? t('Loading...') : t('No channels')
                  }
                  columns={[
                    {
                      id: 'remote-id',
                      header: t('Remote ID'),
                      cell: (channel) => <TableId value={channel.remote_id} />,
                    },
                    {
                      id: 'name',
                      header: t('Name'),
                      cellClassName: 'font-medium',
                      cell: (channel) => channel.name,
                    },
                    {
                      id: 'type',
                      header: t('Type'),
                      cell: (channel) => getChannelTypeLabel(channel.type, t),
                    },
                    {
                      id: 'status',
                      header: t('Status'),
                      cell: (channel) => {
                        const cfg = getChannelStatusBadge(channel.status)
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
                      id: 'group',
                      header: t('Group'),
                      cell: (channel) => channel.group_name || '-',
                    },
                    {
                      id: 'binding',
                      header: t('Bindings'),
                      cell: (channel) =>
                        channel.binding_id > 0 ? (
                          <StatusBadge
                            label={`${t('Bound')} #${channel.binding_id}`}
                            variant='success'
                            copyable={false}
                          />
                        ) : (
                          <StatusBadge
                            label={t('Unbound')}
                            variant='neutral'
                            copyable={false}
                          />
                        ),
                    },
                  ]}
                />
              </>
            )}
          </CardContent>
        </Card>
      ) : null}

      <Card>
        <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
          <CardTitle>{t('Sync Jobs')}</CardTitle>
          <div className='flex flex-wrap items-center gap-2'>
            <Select
              items={upstreamFilterItems}
              value={jobUpstreamFilter}
              onValueChange={(value) => {
                if (value !== null) {
                  setJobUpstreamFilter(value)
                  setJobPage(1)
                }
              }}
            >
              <SelectTrigger className='h-8 w-40'>
                <SelectValue>{upstreamFilterLabel}</SelectValue>
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {upstreamFilterItems.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <Select
              items={stateFilterItems}
              value={jobStateFilter}
              onValueChange={(value) => {
                if (value !== null) {
                  setJobStateFilter(value)
                  setJobPage(1)
                }
              }}
            >
              <SelectTrigger className='h-8 w-32'>
                <SelectValue>{stateFilterLabel}</SelectValue>
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {stateFilterItems.map((item) => (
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
              onClick={() => void jobsQuery.refetch()}
            >
              {t('Refresh')}
            </Button>
          </div>
        </CardHeader>
        <CardContent className='space-y-3'>
          <StaticDataTable
            data={jobs}
            getRowKey={(job) => job.id}
            emptyClassName='text-muted-foreground py-8'
            emptyContent={
              jobsQuery.isLoading ? t('Loading...') : t('No sync jobs')
            }
            columns={[
              {
                id: 'id',
                header: t('ID'),
                cell: (job) => <TableId value={job.id} />,
              },
              {
                id: 'upstream',
                header: t('Upstream'),
                cell: (job: SupplySyncJob) => upstreamName(job.upstream_id),
              },
              {
                id: 'kind',
                header: t('Kind'),
                cell: (job) => {
                  const match = SUPPLY_SYNC_KIND_OPTIONS.find(
                    (option) => option.value === job.kind
                  )
                  return match ? t(match.labelKey) : job.kind || '-'
                },
              },
              {
                id: 'trigger',
                header: t('Trigger'),
                cell: (job) => {
                  const cfg = resolveBadgeConfig(
                    SUPPLY_SYNC_TRIGGER_CONFIG,
                    job.trigger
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
                id: 'state',
                header: t('State'),
                cell: (job) => {
                  const cfg = resolveBadgeConfig(
                    SUPPLY_SYNC_STATE_CONFIG,
                    job.state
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
                id: 'time',
                header: t('Started At'),
                cell: (job) => (
                  <div className='space-y-0.5 text-xs'>
                    <div>{formatTimestamp(job.started_at)}</div>
                    <div className='text-muted-foreground'>
                      {t('Created At')}: {formatTimestamp(job.created_at)}
                    </div>
                  </div>
                ),
              },
              {
                id: 'summary',
                header: t('Summary'),
                cell: (job) => {
                  if (job.error) {
                    return (
                      <div
                        className='text-destructive max-w-72 truncate text-xs'
                        title={job.error}
                      >
                        {job.error}
                      </div>
                    )
                  }
                  return (
                    <span className='text-xs'>
                      {parseJobSummary(job.summary, t)}
                    </span>
                  )
                },
              },
            ]}
          />
          {jobsTotal > 0 ? (
            <SupplyPagination
              page={jobPage}
              total={jobsTotal}
              pageSize={SUPPLY_PAGE_SIZE}
              onPageChange={setJobPage}
            />
          ) : null}
        </CardContent>
      </Card>

      {dialogTarget ? (
        <UpstreamDialog
          key={
            dialogTarget.mode === 'edit'
              ? `edit-${dialogTarget.upstream.id}`
              : 'create'
          }
          upstream={
            dialogTarget.mode === 'edit' ? dialogTarget.upstream : undefined
          }
          encryptReady={encryptReady}
          onClose={() => setDialogTarget(null)}
        />
      ) : null}

      {deleteTarget ? (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open && !deleting) setDeleteTarget(null)
          }}
          title={t('Delete Upstream?')}
          desc={
            <>
              <span className='font-semibold'>{deleteTarget.name}</span>
              {t(
                '. This removes the upstream connection and its catalog snapshot. Upstreams with unarchived bindings cannot be deleted.'
              )}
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

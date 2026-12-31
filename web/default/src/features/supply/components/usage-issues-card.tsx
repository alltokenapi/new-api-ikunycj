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
import { formatTimestamp } from '@/lib/format'

import {
  SUPPLY_ISSUE_KIND_CONFIG,
  SUPPLY_ISSUE_KIND_FILTERS,
  SUPPLY_ISSUE_STATE_CONFIG,
  SUPPLY_PAGE_SIZE,
  isResolvableIssueKind,
} from '../constants'
import { formatIssueDetail, resolveBadgeConfig } from '../format'
import { useSupplyUsageIssues } from '../hooks'
import type { SupplyUpstream, SupplyUsageIssue } from '../types'
import { IssueResolveDialog } from './issue-resolve-dialog'
import { SupplyPagination } from './supply-pagination'

const ALL = 'all'

type UsageIssuesCardProps = {
  upstreams: SupplyUpstream[]
  upstreamName: (id: number) => string
}

export function UsageIssuesCard(props: UsageIssuesCardProps) {
  const { t } = useTranslation()
  const [stateFilter, setStateFilter] = useState('open')
  const [upstreamFilter, setUpstreamFilter] = useState(ALL)
  const [kindFilter, setKindFilter] = useState(ALL)
  const [page, setPage] = useState(1)
  const [resolving, setResolving] = useState<SupplyUsageIssue | null>(null)

  const upstreamId = upstreamFilter === ALL ? undefined : Number(upstreamFilter)

  const params = useMemo(
    () => ({
      state: stateFilter,
      upstream_id: upstreamId,
      kind: kindFilter === ALL ? undefined : kindFilter,
      p: page,
      page_size: SUPPLY_PAGE_SIZE,
    }),
    [stateFilter, upstreamId, kindFilter, page]
  )

  const query = useSupplyUsageIssues(params)
  const issues = query.data?.data?.items ?? []
  const total = query.data?.data?.total ?? 0

  const upstreamItems = useMemo(
    () => [
      { value: ALL, label: t('All') },
      ...props.upstreams.map((upstream) => ({
        value: String(upstream.id),
        label: upstream.name,
      })),
    ],
    [props.upstreams, t]
  )
  const stateItems = useMemo(
    () => [
      { value: 'open', label: t('Open') },
      { value: ALL, label: t('All') },
    ],
    [t]
  )
  const kindItems = useMemo(
    () => [
      { value: ALL, label: t('All Types') },
      ...SUPPLY_ISSUE_KIND_FILTERS.map((kind) => ({
        value: kind.value,
        label: t(kind.labelKey),
      })),
    ],
    [t]
  )

  const stateLabel =
    stateItems.find((item) => item.value === stateFilter)?.label ?? 'Open'
  const upstreamLabel =
    upstreamItems.find((item) => item.value === upstreamFilter)?.label ??
    t('All')
  const kindLabel =
    kindItems.find((item) => item.value === kindFilter)?.label ?? t('All Types')

  const handleFilter = (setter: (value: string) => void) => (value: string) => {
    setter(value)
    setPage(1)
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Usage Issues')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-3'>
        <div className='flex flex-wrap items-center gap-2'>
          <Select
            items={stateItems}
            value={stateFilter}
            onValueChange={(value) => {
              if (value !== null) handleFilter(setStateFilter)(value)
            }}
          >
            <SelectTrigger className='h-8 w-32'>
              <SelectValue>{stateLabel}</SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {stateItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <Select
            items={upstreamItems}
            value={upstreamFilter}
            onValueChange={(value) => {
              if (value !== null) handleFilter(setUpstreamFilter)(value)
            }}
          >
            <SelectTrigger className='h-8 w-40'>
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
          <Select
            items={kindItems}
            value={kindFilter}
            onValueChange={(value) => {
              if (value !== null) handleFilter(setKindFilter)(value)
            }}
          >
            <SelectTrigger className='h-8 w-36'>
              <SelectValue>{kindLabel}</SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {kindItems.map((item) => (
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

        <StaticDataTable
          data={issues}
          getRowKey={(issue) => issue.id}
          emptyClassName='text-muted-foreground py-8'
          emptyContent={query.isLoading ? t('Loading...') : t('No data')}
          columns={[
            {
              id: 'id',
              header: t('ID'),
              cell: (issue) => <TableId value={issue.id} />,
            },
            {
              id: 'kind',
              header: t('Kind'),
              cell: (issue) => {
                const cfg = resolveBadgeConfig(
                  SUPPLY_ISSUE_KIND_CONFIG,
                  issue.kind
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
              header: t('Status'),
              cell: (issue) => {
                const cfg = resolveBadgeConfig(
                  SUPPLY_ISSUE_STATE_CONFIG,
                  issue.state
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
              id: 'upstream',
              header: t('Upstream'),
              cell: (issue) => props.upstreamName(issue.upstream_id),
            },
            {
              id: 'binding',
              header: t('Binding'),
              cell: (issue) =>
                issue.binding_id > 0 ? (
                  <TableId value={issue.binding_id} />
                ) : (
                  '-'
                ),
            },
            {
              id: 'detail',
              header: t('Details'),
              cell: (issue) => formatIssueDetail(issue, t),
            },
            {
              id: 'created',
              header: t('Created At'),
              cell: (issue) => formatTimestamp(issue.created_at),
            },
            {
              id: 'resolved',
              header: t('Resolved At'),
              cell: (issue) => formatTimestamp(issue.resolved_at),
            },
            {
              id: 'actions',
              header: t('Actions'),
              className: 'text-right',
              cellClassName: 'text-right',
              cell: (issue) =>
                issue.state === 'open' && isResolvableIssueKind(issue.kind) ? (
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => setResolving(issue)}
                  >
                    {t('Resolve')}
                  </Button>
                ) : (
                  '-'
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

      {resolving ? (
        <IssueResolveDialog
          key={resolving.id}
          issue={resolving}
          onClose={() => setResolving(null)}
        />
      ) : null}
    </Card>
  )
}

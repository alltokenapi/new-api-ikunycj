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
import { ChevronDown, ChevronRight } from 'lucide-react'
import { Fragment, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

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
import { TableCell, TableRow } from '@/components/ui/table'
import { formatNumber } from '@/lib/format'

import { getChannelStatusBadge } from '../format'
import { useSupplyModelGaps, useSupplyUpstreams } from '../hooks'
import type { ModelGap, ModelGapChannel, ModelGapSource } from '../types'

const ALL = 'all'

type GapStats = {
  modelCount: number
  sourceCount: number
  channelCount: number
  boundCount: number
}

function collectStats(gaps: ModelGap[]): GapStats {
  const upstreamIds = new Set<number>()
  let channelCount = 0
  let boundCount = 0
  for (const gap of gaps) {
    for (const source of gap.sources) {
      upstreamIds.add(source.upstream_id)
      channelCount += source.channels.length
      for (const channel of source.channels) {
        if (channel.bound) boundCount += 1
      }
    }
  }
  return {
    modelCount: gaps.length,
    sourceCount: upstreamIds.size,
    channelCount,
    boundCount,
  }
}

export function ModelGaps() {
  const { t } = useTranslation()
  const upstreamsQuery = useSupplyUpstreams()
  const upstreams = useMemo(
    () => upstreamsQuery.data?.data ?? [],
    [upstreamsQuery.data]
  )
  const [upstreamFilter, setUpstreamFilter] = useState(ALL)
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())

  const upstreamId = upstreamFilter === ALL ? undefined : Number(upstreamFilter)
  const gapsQuery = useSupplyModelGaps(upstreamId)
  const gaps = useMemo(
    () => gapsQuery.data?.data?.items ?? [],
    [gapsQuery.data]
  )
  const stats = useMemo(() => collectStats(gaps), [gaps])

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

  const toggleModel = (model: string) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(model)) next.delete(model)
      else next.add(model)
      return next
    })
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

  if (gapsQuery.isError) {
    return (
      <ErrorState
        onRetry={() => void gapsQuery.refetch()}
        description={t('Failed to load')}
      />
    )
  }

  return (
    <Card>
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <div className='space-y-1'>
          <CardTitle>{t('Model Gaps')}</CardTitle>
          <p className='text-muted-foreground text-xs'>
            {t('Models offered upstream but not enabled locally')}
          </p>
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <Select
            items={upstreamItems}
            value={upstreamFilter}
            onValueChange={(value) => {
              if (value !== null) {
                setUpstreamFilter(value)
                setExpanded(new Set())
              }
            }}
          >
            <SelectTrigger className='h-8 w-44'>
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
          <Button
            variant='outline'
            size='sm'
            onClick={() => void gapsQuery.refetch()}
          >
            {t('Refresh')}
          </Button>
        </div>
      </CardHeader>
      <CardContent className='space-y-3'>
        <div className='grid grid-cols-2 gap-3 md:grid-cols-4'>
          <GapStat label={t('Models')} value={stats.modelCount} />
          <GapStat label={t('Sources')} value={stats.sourceCount} />
          <GapStat label={t('Channels')} value={stats.channelCount} />
          <GapStat label={t('Bound')} value={stats.boundCount} />
        </div>

        <StaticDataTable
          data={gaps}
          getRowKey={(gap) => gap.model}
          emptyClassName='text-muted-foreground py-8'
          emptyContent={
            gapsQuery.isLoading ? t('Loading...') : t('No model gaps')
          }
          columns={[
            { id: 'model', header: t('Model') },
            { id: 'sources', header: t('Sources') },
            { id: 'channels', header: t('Channels') },
            { id: 'actions', header: t('Details'), className: 'text-right' },
          ]}
          renderRow={(gap) => {
            const isExpanded = expanded.has(gap.model)
            const channelCount = gap.sources.reduce(
              (sum, source) => sum + source.channels.length,
              0
            )
            const boundCount = gap.sources.reduce(
              (sum, source) =>
                sum + source.channels.filter((channel) => channel.bound).length,
              0
            )
            return (
              <Fragment key={gap.model}>
                <TableRow>
                  <TableCell className='font-mono'>{gap.model}</TableCell>
                  <TableCell>
                    <div className='flex flex-wrap gap-1'>
                      {gap.sources.map((source) => (
                        <StatusBadge
                          key={source.upstream_id}
                          label={source.upstream_name}
                          variant={source.in_model_list ? 'info' : 'neutral'}
                          copyable={false}
                        />
                      ))}
                    </div>
                  </TableCell>
                  <TableCell className='tabular-nums'>
                    {channelCount > 0
                      ? `${formatNumber(boundCount)} / ${formatNumber(channelCount)}`
                      : '-'}
                  </TableCell>
                  <TableCell className='text-right'>
                    <Button
                      variant='ghost'
                      size='sm'
                      aria-expanded={isExpanded}
                      onClick={() => toggleModel(gap.model)}
                    >
                      {isExpanded ? (
                        <ChevronDown className='size-4' />
                      ) : (
                        <ChevronRight className='size-4' />
                      )}
                      {t('Details')}
                    </Button>
                  </TableCell>
                </TableRow>
                {isExpanded ? (
                  <TableRow>
                    <TableCell colSpan={4} className='bg-muted/30'>
                      <div className='space-y-2'>
                        {gap.sources.map((source) => (
                          <GapSourceBlock
                            key={source.upstream_id}
                            source={source}
                          />
                        ))}
                      </div>
                    </TableCell>
                  </TableRow>
                ) : null}
              </Fragment>
            )
          }}
        />
      </CardContent>
    </Card>
  )
}

function GapSourceBlock(props: { source: ModelGapSource }) {
  const { t } = useTranslation()
  const { source } = props
  return (
    <div className='rounded-lg border p-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <span className='text-sm font-medium'>{source.upstream_name}</span>
        <StatusBadge
          label={source.in_model_list ? t('In Model List') : t('Channel Only')}
          variant={source.in_model_list ? 'info' : 'neutral'}
          copyable={false}
        />
      </div>
      {source.channels.length > 0 ? (
        <div className='mt-2 flex flex-col gap-1.5'>
          {source.channels.map((channel) => (
            <GapChannelRow key={channel.remote_id} channel={channel} />
          ))}
        </div>
      ) : (
        <div className='text-muted-foreground mt-2 text-xs'>
          {t('No channels')}
        </div>
      )}
    </div>
  )
}

function GapChannelRow(props: { channel: ModelGapChannel }) {
  const { t } = useTranslation()
  const { channel } = props
  const statusBadge = getChannelStatusBadge(channel.status)
  return (
    <div className='flex flex-wrap items-center gap-2 text-xs'>
      <span className='font-medium'>{channel.name}</span>
      <TableId value={channel.remote_id} />
      <span className='text-muted-foreground'>{channel.group_name || '-'}</span>
      <StatusBadge
        label={t(statusBadge.labelKey)}
        variant={statusBadge.variant}
        copyable={false}
      />
      <StatusBadge
        label={channel.bound ? t('Bound') : t('Unbound')}
        variant={channel.bound ? 'success' : 'neutral'}
        copyable={false}
      />
    </div>
  )
}

function GapStat(props: { label: string; value: number }) {
  return (
    <div className='rounded-lg border px-3 py-2'>
      <div className='text-muted-foreground text-xs'>{props.label}</div>
      <div className='text-lg font-medium tabular-nums'>
        {formatNumber(props.value)}
      </div>
    </div>
  )
}

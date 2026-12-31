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
import { useQuery } from '@tanstack/react-query'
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

import { getSupplyUpstreamCatalog } from '../api'
import { SUPPLY_UPSTREAM_MODE_CONFIG } from '../constants'
import {
  getChannelStatusBadge,
  getChannelTypeLabel,
  resolveBadgeConfig,
} from '../format'
import { supplyQueryKeys } from '../hooks'
import type { SupplyCatalogChannel, SupplyUpstream } from '../types'
import { BindChannelDialog } from './bind-channel-dialog'

type UnboundChannelsCardProps = {
  upstreams: SupplyUpstream[]
}

export function UnboundChannelsCard(props: UnboundChannelsCardProps) {
  const { t } = useTranslation()
  const [selectedId, setSelectedId] = useState<string>(() =>
    props.upstreams.length > 0 ? String(props.upstreams[0].id) : ''
  )
  const [binding, setBinding] = useState<SupplyCatalogChannel | null>(null)

  const upstreamId = selectedId ? Number(selectedId) : 0
  const upstreamItems = useMemo(
    () =>
      props.upstreams.map((upstream) => ({
        value: String(upstream.id),
        label: upstream.name,
      })),
    [props.upstreams]
  )
  const selectedUpstream = props.upstreams.find((u) => u.id === upstreamId)
  const selectedLabel = selectedUpstream?.name ?? t('Select')

  const catalogQuery = useQuery({
    queryKey: supplyQueryKeys.catalog(upstreamId),
    queryFn: () => getSupplyUpstreamCatalog(upstreamId),
    enabled: upstreamId > 0,
  })

  const channels = useMemo(() => {
    const all = catalogQuery.data?.data?.channels ?? []
    return all.filter((channel) => channel.binding_id === 0 && !channel.phase)
  }, [catalogQuery.data?.data?.channels])

  const modeConfig = selectedUpstream
    ? resolveBadgeConfig(SUPPLY_UPSTREAM_MODE_CONFIG, selectedUpstream.mode)
    : null

  return (
    <Card>
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <CardTitle className='flex items-center gap-2'>
          {t('Unbound Channels')}
          {modeConfig ? (
            <StatusBadge
              label={t(modeConfig.labelKey)}
              variant={modeConfig.variant}
              copyable={false}
            />
          ) : null}
        </CardTitle>
        <div className='flex items-center gap-2'>
          <Select
            items={upstreamItems}
            value={selectedId}
            onValueChange={(value) => {
              if (value !== null) setSelectedId(value)
            }}
            disabled={upstreamItems.length === 0}
          >
            <SelectTrigger className='h-8 w-44'>
              <SelectValue placeholder={t('Upstream')}>
                {selectedLabel}
              </SelectValue>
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
            disabled={upstreamId <= 0}
            onClick={() => void catalogQuery.refetch()}
          >
            {t('Refresh')}
          </Button>
        </div>
      </CardHeader>
      <CardContent>
        <StaticDataTable
          data={channels}
          getRowKey={(channel) => channel.remote_id}
          emptyClassName='text-muted-foreground py-8'
          emptyContent={
            catalogQuery.isLoading ? t('Loading...') : t('No unbound channels')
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
              id: 'actions',
              header: t('Actions'),
              className: 'text-right',
              cellClassName: 'text-right',
              cell: (channel) => (
                <Button
                  size='sm'
                  variant='outline'
                  onClick={() => setBinding(channel)}
                >
                  {t('Bind')}
                </Button>
              ),
            },
          ]}
        />
      </CardContent>

      {binding ? (
        <BindChannelDialog
          key={binding.remote_id}
          upstreamId={upstreamId}
          channel={binding}
          onClose={() => setBinding(null)}
        />
      ) : null}
    </Card>
  )
}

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
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'

import { useSupplyUpstreams } from '../hooks'
import { UnboundChannelsCard } from './unbound-channels-card'
import { UnknownBindingsCard } from './unknown-bindings-card'
import { UsageIssuesCard } from './usage-issues-card'

export function KeyReview() {
  const { t } = useTranslation()
  const upstreamsQuery = useSupplyUpstreams()
  const upstreams = upstreamsQuery.data?.data ?? []

  const upstreamName = (id: number) => {
    const found = upstreams.find((upstream) => upstream.id === id)
    return found?.name ?? `#${id}`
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

  return (
    <div className='flex flex-col gap-4'>
      <UsageIssuesCard upstreams={upstreams} upstreamName={upstreamName} />
      <UnknownBindingsCard upstreamName={upstreamName} />
      <UnboundChannelsCard upstreams={upstreams} />
    </div>
  )
}

import { useTranslation } from 'react-i18next'

import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { GroupBadge } from '@/components/group-badge'

import {
  getAvailableGroups,
  getConfiguredGroupRatio,
} from '../lib/model-helpers'
import {
  type VideoPricing,
  type VideoRate,
  videoRatesForGroup,
} from '../lib/video-pricing'
import type { PricingModel } from '../types'

export function VideoPricingDetails(props: {
  pricing: VideoPricing
  model: PricingModel
  groupRatio: Record<string, number>
  usableGroup: Record<string, { desc: string; ratio: number }>
}) {
  const { t } = useTranslation()
  const perSecond = props.pricing.unit === 'USD / second'
  const groups = getAvailableGroups(props.model, props.usableGroup)
  const columns: StaticDataTableColumn<VideoRate>[] = [
    {
      id: 'resolution',
      header: t('Resolution'),
      cell: (row) => row.resolution,
    },
    {
      id: 'rate',
      header: perSecond ? t('Price') : t('No video input'),
      className: 'text-right',
      cellClassName: 'text-right font-mono',
      cell: (row) => row.rate,
    },
  ]
  if (!perSecond) {
    columns.push({
      id: 'with-video',
      header: t('With video input'),
      className: 'text-right',
      cellClassName: 'text-right font-mono',
      cell: (row) => row.withVideo,
    })
  }
  return (
    <div className='space-y-3 text-sm'>
      {(groups.length ? groups : ['']).map((group) => (
        <div key={group} className='space-y-2'>
          <div className='flex flex-wrap items-center gap-2'>
            {group && <GroupBadge group={group} size='sm' />}
            <span className='font-medium'>{t(props.pricing.unit)}</span>
          </div>
          <StaticDataTable
            data={videoRatesForGroup(
              props.pricing,
              props.model.model_price,
              getConfiguredGroupRatio(props.groupRatio, group)
            )}
            getRowKey={(row) => row.resolution}
            columns={columns}
          />
        </div>
      ))}
      <p>
        {perSecond
          ? t(
              'Wan bills output seconds plus all reference video seconds at the output resolution.'
            )
          : t(
              'Seedance bills completion tokens. Only a reference video selects the video input rate.'
            )}
      </p>
      <p>
        {t(
          'T2V, I2V and R2V without video use the same rate. Images, reference audio and audio output cost no extra.'
        )}
      </p>
      <p className='text-muted-foreground'>
        {t(
          'We reserve an estimate at submission and adjust it to reported usage. Without usage data the estimate stands.'
        )}
      </p>
      <a
        className='inline-block underline underline-offset-2'
        target='_blank'
        rel='noreferrer'
        href={props.pricing.source}
      >
        {t('Official reference price')}
      </a>
    </div>
  )
}

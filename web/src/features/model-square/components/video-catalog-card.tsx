import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import type { PricingModel } from '@/features/pricing/types'
import { getLobeIcon } from '@/lib/lobe-icon'

import type { VideoCatalogEntry } from '../lib/video-catalog'

export function VideoCatalogCard(props: {
  entry: VideoCatalogEntry
  model?: PricingModel
  onClick?: () => void
}) {
  const { t } = useTranslation()
  const { entry } = props
  const vendor = props.model?.vendor_name || entry.vendor

  return (
    <article className='bg-card flex min-w-0 flex-col gap-1.5 rounded-xl border p-3'>
      <div className='flex flex-wrap items-center justify-between gap-1.5'>
        {props.onClick ? (
          <Button
            variant='link'
            type='button'
            onClick={props.onClick}
            className='text-foreground h-auto min-w-0 justify-start p-0 text-left text-sm font-semibold whitespace-normal'
          >
            {entry.name}
          </Button>
        ) : (
          <h3 className='text-sm font-semibold'>{entry.name}</h3>
        )}
        {vendor && (
          <span className='text-muted-foreground inline-flex items-center gap-1 text-xs'>
            {props.model?.vendor_icon &&
              getLobeIcon(props.model.vendor_icon, 14)}
            {vendor}
          </span>
        )}
      </div>
      <div className='flex flex-wrap items-baseline gap-x-2 gap-y-1'>
        <a
          href={entry.source}
          target='_blank'
          rel='noreferrer'
          className='text-muted-foreground text-xs underline underline-offset-2'
        >
          {t('Official reference price')}
        </a>
        <span className='font-mono text-sm font-semibold'>
          {entry.rate} {t(entry.unit)}
        </span>
      </div>
      <p className='text-muted-foreground text-xs'>
        {entry.resolution} · {t(entry.basis)}
      </p>
      {props.onClick && entry.vendor && (
        <div className='mt-auto flex flex-wrap items-center justify-between gap-1 pt-1'>
          <span className='text-muted-foreground text-xs'>T2V · I2V · R2V</span>
          <Button
            variant='link'
            size='xs'
            className='px-0'
            onClick={props.onClick}
          >
            {t('Pricing details')}
          </Button>
        </div>
      )}
    </article>
  )
}

import { useTranslation } from 'react-i18next'

import type { VideoCatalogEntry } from '../lib/video-catalog'

export function VideoCatalogCard(props: {
  entry: VideoCatalogEntry
  onClick?: () => void
}) {
  const { t } = useTranslation()
  const { entry } = props

  return (
    <article className='bg-card flex min-w-0 flex-col gap-1.5 rounded-xl border p-3'>
      <div className='flex flex-wrap items-center justify-between gap-1.5'>
        {props.onClick ? (
          <button
            type='button'
            onClick={props.onClick}
            className='text-left text-sm font-semibold hover:underline'
          >
            {entry.name}
          </button>
        ) : (
          <>
            <h3 className='text-sm font-semibold'>{entry.name}</h3>
            <span className='text-muted-foreground text-xs'>
              {t('Not available')}
            </span>
          </>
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
    </article>
  )
}

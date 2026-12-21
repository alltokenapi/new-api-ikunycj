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
import { Copy } from 'lucide-react'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type { BillingMode, ModelSquareModel, ModelSquareVendor } from '../types'

const BILLING_MODE_LABELS: Record<BillingMode, string> = {
  'pay-as-you-go': 'Pay as you go',
  tiered: 'Tiered pricing',
  'per-call': 'Per call',
}

const BILLING_MODE_CLASSES: Record<BillingMode, string> = {
  'pay-as-you-go':
    'bg-emerald-50 text-emerald-600 dark:bg-emerald-500/10 dark:text-emerald-400',
  tiered: 'bg-blue-50 text-blue-600 dark:bg-blue-500/10 dark:text-blue-400',
  'per-call':
    'bg-amber-50 text-amber-600 dark:bg-amber-500/10 dark:text-amber-400',
}

const CAPABILITY_LABELS: Record<ModelSquareModel['capability'], string> = {
  text: 'Text generation',
  image: 'Image generation',
  audio: 'Audio generation',
  video: 'Video generation',
}

export interface ModelSquareCardProps {
  model: ModelSquareModel
  vendor?: ModelSquareVendor
  onClick?: () => void
}

export const ModelSquareCard = memo(function ModelSquareCard(
  props: ModelSquareCardProps
) {
  const { t } = useTranslation()
  const { copyToClipboard } = useCopyToClipboard()
  const model = props.model
  const price = model.officialPrice

  const handleCopy = (e: React.SyntheticEvent) => {
    e.stopPropagation()
    copyToClipboard(model.name)
  }

  let priceRow: React.ReactNode = null
  if (price.perCall) {
    priceRow = (
      <span>
        {t('Official reference price')}{' '}
        <span className='font-mono'>
          {t('{{price}} per call', { price: price.perCall })}
        </span>
      </span>
    )
  } else if (price.input || price.output) {
    priceRow = (
      <span className='flex flex-wrap items-center gap-x-3 gap-y-0.5'>
        <span>{t('Official reference price')}</span>
        {price.input && (
          <span>
            {t('Input')} <span className='font-mono'>{price.input}</span>
          </span>
        )}
        {price.output && (
          <span>
            {t('Output')} <span className='font-mono'>{price.output}</span>
          </span>
        )}
      </span>
    )
  }

  return (
    <button
      type='button'
      onClick={props.onClick}
      className='border-border/70 bg-card hover:border-border hover:bg-muted/20 flex min-h-[168px] w-full flex-col rounded-xl border p-3.5 text-left transition-colors'
    >
      <div className='flex items-center gap-1.5'>
        <span className='flex size-5 shrink-0 items-center justify-center'>
          {props.vendor?.icon ? (
            getLobeIcon(props.vendor.icon, 20)
          ) : (
            <span className='bg-muted size-5 rounded-full' />
          )}
        </span>
        <span className='text-foreground min-w-0 truncate text-sm font-semibold'>
          {model.name}
        </span>
        <span
          role='button'
          tabIndex={0}
          onClick={handleCopy}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') handleCopy(e)
          }}
          className='text-muted-foreground/60 hover:text-foreground shrink-0 rounded p-0.5 transition-colors'
          aria-label={t('Copy model name')}
        >
          <Copy className='size-3.5' />
        </span>
      </div>

      <div className='text-muted-foreground mt-0.5 text-[11px]'>
        {t(CAPABILITY_LABELS[model.capability])}
      </div>

      <p className='text-muted-foreground/80 mt-2 line-clamp-2 flex-1 text-xs leading-relaxed'>
        {model.description}
      </p>

      <div className='mt-3 flex items-center justify-between gap-2'>
        <div className='flex min-w-0 flex-wrap gap-1'>
          {model.tags.map((tag) => (
            <span
              key={tag}
              className='bg-muted text-muted-foreground rounded px-1.5 py-0.5 text-[10px]'
            >
              {t(tag)}
            </span>
          ))}
        </div>
        <div className='flex shrink-0 items-center gap-1'>
          <span
            className={cn(
              'rounded px-1.5 py-0.5 text-[10px] font-medium',
              BILLING_MODE_CLASSES[model.billingMode]
            )}
          >
            {t(BILLING_MODE_LABELS[model.billingMode])}
          </span>
          {model.discount && (
            <span className='rounded bg-violet-50 px-1.5 py-0.5 text-[10px] font-medium text-violet-600 dark:bg-violet-500/10 dark:text-violet-400'>
              {t(model.discount)}
            </span>
          )}
        </div>
      </div>

      {priceRow && (
        <div className='text-muted-foreground/70 mt-2 text-[11px]'>
          {priceRow}
        </div>
      )}
    </button>
  )
})

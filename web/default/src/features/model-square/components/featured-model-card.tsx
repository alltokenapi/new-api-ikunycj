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

import { DEFAULT_TOKEN_UNIT } from '@/features/pricing/constants'
import {
  formatPrice,
  formatRequestPrice,
  parseTags,
} from '@/features/pricing/lib'
import type { PricingModel } from '@/features/pricing/types'
import { cn } from '@/lib/utils'

const FEATURED_GRADIENTS: Record<string, string> = {
  openai: 'from-[#2b2440] via-[#1f1b2e] to-[#0f0d1a]',
  anthropic: 'from-[#3d3526] via-[#2b251b] to-[#16130e]',
  google: 'from-[#1f3a2d] via-[#172a21] to-[#0c1712]',
  xai: 'from-[#22252b] via-[#17191d] to-[#0c0d10]',
  deepseek: 'from-[#1d2f4a] via-[#142033] to-[#0a101a]',
}

export interface FeaturedModelCardProps {
  model: PricingModel
  priceRate?: number
  usdExchangeRate?: number
  discountLabel?: string
  variantLabel?: string
  onClick?: () => void
}

export function FeaturedModelCard(props: FeaturedModelCardProps) {
  const { t } = useTranslation()
  const model = props.model
  const tokenUnit = DEFAULT_TOKEN_UNIT
  const priceRate = props.priceRate ?? 1
  const usdExchangeRate = props.usdExchangeRate ?? 1

  const tags = parseTags(model.tags)
  const highlights =
    tags.length > 0
      ? tags.slice(0, 3)
      : (model.supported_endpoint_types ?? []).slice(0, 3)

  const isRequest = model.quota_type === 1
  const inputPrice = isRequest
    ? '—'
    : formatPrice(
        model,
        'input',
        tokenUnit,
        false,
        priceRate,
        usdExchangeRate
      )
  const outputPrice = isRequest
    ? formatRequestPrice(model, false, priceRate, usdExchangeRate)
    : formatPrice(
        model,
        'output',
        tokenUnit,
        false,
        priceRate,
        usdExchangeRate
      )

  const vendorKey = (model.vendor_name ?? '').toLowerCase()

  return (
    <button
      type='button'
      onClick={props.onClick}
      className={cn(
        'relative flex min-h-[168px] w-full flex-col justify-between overflow-hidden rounded-2xl bg-gradient-to-br p-4 text-left text-white shadow-sm transition-transform hover:scale-[1.01]',
        FEATURED_GRADIENTS[vendorKey] ??
          'from-zinc-800 via-zinc-900 to-black'
      )}
    >
      <div>
        <div className='flex items-start justify-between gap-2'>
          <h3 className='truncate text-lg font-bold tracking-tight'>
            {model.model_name}
          </h3>
          {props.discountLabel && (
            <span className='shrink-0 rounded-md bg-emerald-400/20 px-1.5 py-0.5 text-[11px] font-bold text-emerald-300'>
              {t('Lowest {{discount}} discount', {
                discount: props.discountLabel,
              })}
            </span>
          )}
        </div>
        {props.variantLabel && (
          <p className='mt-1 text-xs font-medium text-white/80'>
            {props.variantLabel}
          </p>
        )}
        {highlights.length > 0 && (
          <p className='mt-1 truncate text-xs text-white/60'>
            {highlights.join(' · ')}
          </p>
        )}
      </div>

      <div className='mt-4 grid grid-cols-3 gap-2'>
        <div>
          <div className='font-mono text-base font-semibold'>{inputPrice}</div>
          <div className='mt-0.5 text-[11px] text-white/50'>
            {t('Current input price / 1M')}
          </div>
        </div>
        <div>
          <div className='font-mono text-base font-semibold'>{outputPrice}</div>
          <div className='mt-0.5 text-[11px] text-white/50'>
            {t('Current output price / 1M')}
          </div>
        </div>
        <div>
          <div className='font-mono text-base font-semibold'>—</div>
          <div className='mt-0.5 text-[11px] text-white/50'>
            {t('Platform success rate')}
          </div>
        </div>
      </div>
    </button>
  )
}

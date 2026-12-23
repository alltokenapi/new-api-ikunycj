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
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import type { PricingModel } from '@/features/pricing/types'
import { getLobeIcon } from '@/lib/lobe-icon'

export interface ModelSquareCompactCardProps {
  model: PricingModel
  discountLabel?: string
  variantLabel?: string
  onClick?: () => void
}

export const ModelSquareCompactCard = memo(function ModelSquareCompactCard(
  props: ModelSquareCompactCardProps
) {
  const { t } = useTranslation()
  const model = props.model
  const iconKey = model.icon || model.vendor_icon

  return (
    <button
      type='button'
      onClick={props.onClick}
      className='border-border/70 bg-card hover:border-border hover:bg-muted/20 flex w-full items-center gap-3 rounded-xl border px-3 py-2.5 text-left transition-colors'
    >
      <span className='border-border/60 flex size-9 shrink-0 items-center justify-center rounded-lg border'>
        {iconKey ? (
          getLobeIcon(iconKey, 20)
        ) : (
          <span className='bg-muted size-5 rounded-full' />
        )}
      </span>
      <span className='min-w-0 flex-1'>
        <span className='flex items-center gap-1.5'>
          <span className='text-foreground block truncate text-sm font-semibold'>
            {model.model_name}
          </span>
          {props.discountLabel && (
            <span className='shrink-0 rounded bg-emerald-500/10 px-1 py-0.5 text-[11px] font-bold text-emerald-500 dark:text-emerald-400'>
              {t('Lowest {{discount}} discount', {
                discount: props.discountLabel,
              })}
            </span>
          )}
        </span>
        <span className='text-muted-foreground mt-0.5 block truncate text-xs'>
          {props.variantLabel || model.description || model.vendor_description || ''}
        </span>
      </span>
    </button>
  )
})

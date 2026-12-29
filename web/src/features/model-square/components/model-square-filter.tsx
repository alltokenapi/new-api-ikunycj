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
import { ListFilter } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { MOCK_TAGS, MOCK_VENDORS } from '../lib/mock-data'

export interface ModelSquareFilterProps {
  vendorFilter: string
  tagFilter: string
  onVendorChange: (vendorId: string) => void
  onTagChange: (tagId: string) => void
  onReset: () => void
  className?: string
}

export function ModelSquareFilter(props: ModelSquareFilterProps) {
  const { t } = useTranslation()

  return (
    <aside
      className={cn(
        'border-border/70 bg-card rounded-xl border p-3',
        props.className
      )}
    >
      <div className='mb-2 flex items-center justify-between'>
        <span className='text-muted-foreground inline-flex items-center gap-1.5 text-xs font-medium'>
          <ListFilter className='size-3.5' />
          {t('Filter')}
        </span>
        <button
          type='button'
          onClick={props.onReset}
          className='text-muted-foreground hover:text-foreground text-xs transition-colors'
        >
          {t('Reset')}
        </button>
      </div>

      <div className='border-border/60 border-b pb-3'>
        <div className='mb-1.5 text-xs font-semibold'>
          {t('Providers')}
        </div>
        <div className='grid grid-cols-2 gap-1'>
          {MOCK_VENDORS.map((vendor) => {
            const active = props.vendorFilter === vendor.id
            return (
              <button
                key={vendor.id}
                type='button'
                onClick={() =>
                  props.onVendorChange(active ? 'all' : vendor.id)
                }
                className={cn(
                  'flex min-w-0 items-center gap-1.5 rounded-md px-1.5 py-1 text-left text-xs transition-colors',
                  active
                    ? 'bg-foreground/5 text-foreground font-medium'
                    : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
                )}
                title={vendor.name}
              >
                <span className='flex size-4 shrink-0 items-center justify-center'>
                  {vendor.icon ? (
                    getLobeIcon(vendor.icon, 16)
                  ) : (
                    <span className='bg-muted size-4 rounded-full' />
                  )}
                </span>
                <span className='min-w-0 flex-1 truncate'>{vendor.name}</span>
                <span className='text-muted-foreground/70 shrink-0 tabular-nums'>
                  {vendor.count}
                </span>
              </button>
            )
          })}
        </div>
      </div>

      <div className='pt-3'>
        <div className='mb-1.5 text-xs font-semibold'>{t('Tags')}</div>
        <div className='flex flex-wrap gap-1'>
          {MOCK_TAGS.map((tag) => {
            const active = props.tagFilter === tag.id
            return (
              <button
                key={tag.id}
                type='button'
                onClick={() => props.onTagChange(tag.id)}
                className={cn(
                  'inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs transition-colors',
                  active
                    ? 'border-foreground/30 bg-foreground/5 text-foreground font-medium'
                    : 'border-border/70 text-muted-foreground hover:bg-muted/60 hover:text-foreground'
                )}
              >
                <span>{t(tag.label)}</span>
                <span className='text-muted-foreground/70 tabular-nums'>
                  {tag.count}
                </span>
              </button>
            )
          })}
        </div>
      </div>
    </aside>
  )
}

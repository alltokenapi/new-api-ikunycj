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
import { Search } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { getLobeIcon } from '@/lib/lobe-icon'

import type { PricingModel } from '@/features/pricing/types'
import { cn } from '@/lib/utils'

import {
  getModelCategory,
  MODEL_CATEGORIES,
  type ModelCategory,
} from '../lib/model-category'

const CATEGORY_LABELS: Record<ModelCategory, string> = {
  text: 'Text generation',
  image: 'Image generation',
  video: 'Video generation',
}

export interface FeaturedConfigDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  models: PricingModel[]
  selectedNames: string[]
  discounts: Record<string, string>
  categories: Record<string, ModelCategory>
  onSave: (
    names: string[],
    discounts: Record<string, string>,
    categories: Record<string, ModelCategory>
  ) => void
}

export function FeaturedConfigDialog(props: FeaturedConfigDialogProps) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<string[]>([])
  const [draftDiscounts, setDraftDiscounts] = useState<
    Record<string, string>
  >({})
  const [draftCategories, setDraftCategories] = useState<
    Record<string, ModelCategory>
  >({})
  const [activeTab, setActiveTab] = useState<'featured' | 'categories'>(
    'featured'
  )
  const [search, setSearch] = useState('')

  useEffect(() => {
    if (props.open) {
      setDraft(props.selectedNames)
      setDraftDiscounts(props.discounts)
      setDraftCategories(props.categories)
      setActiveTab('featured')
      setSearch('')
    }
  }, [props.open, props.selectedNames, props.discounts, props.categories])

  const visibleModels = useMemo(() => {
    const keyword = search.trim().toLowerCase()
    if (!keyword) return props.models
    return props.models.filter((model) =>
      model.model_name.toLowerCase().includes(keyword)
    )
  }, [props.models, search])

  const toggle = (name: string) => {
    setDraft((current) =>
      current.includes(name)
        ? current.filter((item) => item !== name)
        : [...current, name]
    )
  }

  const handleSave = () => {
    props.onSave(draft, draftDiscounts, draftCategories)
    props.onOpenChange(false)
  }

  const setDiscount = (name: string, value: string) => {
    setDraftDiscounts((current) => ({ ...current, [name]: value }))
  }

  const setCategory = (name: string, value: string) => {
    setDraftCategories((current) => {
      const next = { ...current }
      if (value) {
        next[name] = value as ModelCategory
      } else {
        delete next[name]
      }
      return next
    })
  }

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='max-h-[85vh] overflow-hidden sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{t('Configure Featured Models')}</DialogTitle>
          <DialogDescription>
            {t(
              'Choose models to display as featured cards in the Model Square'
            )}
          </DialogDescription>
        </DialogHeader>

        <div className='bg-muted inline-flex self-start rounded-lg p-1'>
          {(
            [
              { id: 'featured', label: 'Configure Featured Models' },
              { id: 'categories', label: 'Model Categories' },
            ] as const
          ).map((item) => (
            <button
              key={item.id}
              type='button'
              onClick={() => setActiveTab(item.id)}
              className={cn(
                'rounded-md px-3 py-1 text-xs font-medium transition-colors',
                activeTab === item.id
                  ? 'bg-background text-foreground shadow-sm'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t(item.label)}
            </button>
          ))}
        </div>

        <div className='relative'>
          <Search className='text-muted-foreground/60 pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2' />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('Search model name')}
            className='pl-8'
          />
        </div>

        <div className='border-border/70 divide-border/60 max-h-[50vh] divide-y overflow-y-auto rounded-lg border'>
          {visibleModels.map((model) => {
            const checked = draft.includes(model.model_name)
            const iconKey = model.icon || model.vendor_icon
            if (activeTab === 'categories') {
              const override = draftCategories[model.model_name] ?? ''
              const autoCategory = getModelCategory(model)
              return (
                <div
                  key={model.model_name}
                  className='hover:bg-muted/40 flex items-center gap-2.5 px-3 py-2'
                >
                  <span className='flex size-5 shrink-0 items-center justify-center'>
                    {iconKey ? (
                      getLobeIcon(iconKey, 16)
                    ) : (
                      <span className='bg-muted size-4 rounded-full' />
                    )}
                  </span>
                  <span className='min-w-0 flex-1'>
                    <span className='block truncate text-sm font-medium'>
                      {model.model_name}
                    </span>
                    {model.vendor_name && (
                      <span className='text-muted-foreground block truncate text-xs'>
                        {model.vendor_name}
                      </span>
                    )}
                  </span>
                  <select
                    value={override}
                    onChange={(e) =>
                      setCategory(model.model_name, e.target.value)
                    }
                    aria-label={`${t('Category')} ${model.model_name}`}
                    className='border-input bg-background h-7 w-36 shrink-0 rounded-md border px-2 text-xs'
                  >
                    <option value=''>
                      {t('Automatic')} ({t(CATEGORY_LABELS[autoCategory])})
                    </option>
                    {MODEL_CATEGORIES.map((category) => (
                      <option key={category} value={category}>
                        {t(CATEGORY_LABELS[category])}
                      </option>
                    ))}
                  </select>
                </div>
              )
            }
            return (
              <div
                key={model.model_name}
                className='hover:bg-muted/40 flex items-center gap-2.5 px-3 py-2'
              >
                <input
                  id={`featured-model-${model.model_name}`}
                  type='checkbox'
                  checked={checked}
                  onChange={() => toggle(model.model_name)}
                  className='size-4 cursor-pointer'
                />
                <label
                  htmlFor={`featured-model-${model.model_name}`}
                  className='flex min-w-0 flex-1 cursor-pointer items-center gap-2.5'
                >
                  <span className='flex size-5 shrink-0 items-center justify-center'>
                    {iconKey ? (
                      getLobeIcon(iconKey, 16)
                    ) : (
                      <span className='bg-muted size-4 rounded-full' />
                    )}
                  </span>
                  <span className='min-w-0 flex-1'>
                    <span className='block truncate text-sm font-medium'>
                      {model.model_name}
                    </span>
                    {model.vendor_name && (
                      <span className='text-muted-foreground block truncate text-xs'>
                        {model.vendor_name}
                      </span>
                    )}
                  </span>
                </label>
                <Input
                  value={draftDiscounts[model.model_name] ?? ''}
                  onChange={(e) =>
                    setDiscount(model.model_name, e.target.value)
                  }
                  placeholder={t('Discount')}
                  aria-label={`${t('Discount')} ${model.model_name}`}
                  className='h-7 w-20 shrink-0 text-xs'
                />
              </div>
            )
          })}
          {visibleModels.length === 0 && (
            <p className='text-muted-foreground py-8 text-center text-sm'>
              {t('No models found')}
            </p>
          )}
        </div>

        <DialogFooter className='items-center sm:justify-between'>
          <span className='text-muted-foreground text-xs'>
            {activeTab === 'featured'
              ? t('{{count}} selected', { count: draft.length })
              : `${Object.keys(draftCategories).length} ${t('Category')}`}
          </span>
          <div className='flex gap-2'>
            <Button
              type='button'
              variant='outline'
              onClick={() => props.onOpenChange(false)}
            >
              {t('Cancel')}
            </Button>
            <Button type='button' onClick={handleSave}>
              {t('Save')}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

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
import { zodResolver } from '@hookform/resolvers/zod'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import z from 'zod'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'

import { MOCK_VENDORS } from '../lib/mock-data'
import type { ModelSquareModel } from '../types'

const modelFormSchema = z.object({
  name: z.string().trim().min(1, 'Model name is required'),
  vendorId: z.string().min(1),
  capability: z.enum(['text', 'image', 'audio', 'video']),
  description: z.string().trim().min(1, 'Description is required'),
  tags: z.string().optional(),
  billingMode: z.enum(['pay-as-you-go', 'tiered', 'per-call']),
  discount: z.string().optional(),
  inputPrice: z.string().optional(),
  outputPrice: z.string().optional(),
  perCallPrice: z.string().optional(),
  featured: z.boolean(),
  highlights: z.string().optional(),
  featuredInput: z.string().optional(),
  featuredOutput: z.string().optional(),
  successRate: z.string().optional(),
})

type ModelFormValues = z.infer<typeof modelFormSchema>

function toFormValues(model: ModelSquareModel | null): ModelFormValues {
  if (!model) {
    return {
      name: '',
      vendorId: 'openai',
      capability: 'text',
      description: '',
      tags: '',
      billingMode: 'pay-as-you-go',
      discount: '',
      inputPrice: '',
      outputPrice: '',
      perCallPrice: '',
      featured: false,
      highlights: '',
      featuredInput: '',
      featuredOutput: '',
      successRate: '',
    }
  }
  return {
    name: model.name,
    vendorId: model.vendorId,
    capability: model.capability,
    description: model.description,
    tags: model.tags.join(', '),
    billingMode: model.billingMode,
    discount: model.discount ?? '',
    inputPrice: model.officialPrice.input ?? '',
    outputPrice: model.officialPrice.output ?? '',
    perCallPrice: model.officialPrice.perCall ?? '',
    featured: Boolean(model.featured),
    highlights: model.featured?.highlights.join(', ') ?? '',
    featuredInput: model.featured?.inputPrice ?? '',
    featuredOutput: model.featured?.outputPrice ?? '',
    successRate: model.featured?.successRate ?? '',
  }
}

function trimOptional(value?: string): string | undefined {
  const trimmed = value?.trim()
  return trimmed ? trimmed : undefined
}

function toModel(values: ModelFormValues, existing: ModelSquareModel | null): ModelSquareModel {
  const tags = (values.tags ?? '')
    .split(',')
    .map((tag) => tag.trim())
    .filter(Boolean)
  const highlights = (values.highlights ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)

  const model: ModelSquareModel = {
    id: existing?.id ?? `custom-${Date.now()}`,
    name: values.name.trim(),
    vendorId: values.vendorId,
    capability: values.capability,
    description: values.description.trim(),
    tags,
    billingMode: values.billingMode,
    discount: trimOptional(values.discount),
    officialPrice: {
      input: trimOptional(values.inputPrice),
      output: trimOptional(values.outputPrice),
      perCall: trimOptional(values.perCallPrice),
    },
    detail: existing?.detail,
  }

  if (values.featured) {
    model.featured = {
      highlights,
      inputPrice: trimOptional(values.featuredInput) ?? '—',
      outputPrice: trimOptional(values.featuredOutput) ?? '—',
      successRate: trimOptional(values.successRate) ?? '—',
    }
  }

  return model
}

export interface ModelAdminDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  models: ModelSquareModel[]
  onSave: (model: ModelSquareModel) => void
  onDelete: (id: string) => void
}

export function ModelAdminDialog(props: ModelAdminDialogProps) {
  const { t } = useTranslation()
  const [editing, setEditing] = useState<ModelSquareModel | null | 'new'>(null)

  const form = useForm<ModelFormValues>({
    resolver: zodResolver(modelFormSchema),
    defaultValues: toFormValues(null),
  })

  const isFormMode = editing !== null
  let dialogTitle = t('Manage Models')
  if (isFormMode) {
    dialogTitle = editing === 'new' ? t('Add Model') : t('Edit Model')
  }

  const openForm = (model: ModelSquareModel | null) => {
    setEditing(model ?? 'new')
    form.reset(toFormValues(model))
  }

  const closeForm = () => {
    setEditing(null)
    form.reset(toFormValues(null))
  }

  const handleSubmit = form.handleSubmit((values) => {
    const existing = editing === 'new' ? null : editing
    props.onSave(toModel(values, existing))
    closeForm()
  })

  const handleOpenChange = (open: boolean) => {
    if (!open) closeForm()
    props.onOpenChange(open)
  }

  return (
    <Dialog open={props.open} onOpenChange={handleOpenChange}>
      <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>{dialogTitle}</DialogTitle>
          <DialogDescription>
            {isFormMode
              ? t('Fill in the model information displayed in the Model Square')
              : t('Create, edit, or remove models shown in the Model Square')}
          </DialogDescription>
        </DialogHeader>

        {!isFormMode && (
          <div className='space-y-2'>
            <div className='flex justify-end'>
              <Button size='sm' onClick={() => openForm(null)} className='gap-1'>
                <Plus className='size-3.5' />
                {t('Add Model')}
              </Button>
            </div>
            <div className='border-border/70 divide-border/60 max-h-[55vh] divide-y overflow-y-auto rounded-lg border'>
              {props.models.map((model) => (
                <div
                  key={model.id}
                  className='flex items-center gap-2 px-3 py-2'
                >
                  <div className='min-w-0 flex-1'>
                    <div className='truncate text-sm font-medium'>
                      {model.name}
                    </div>
                    <div className='text-muted-foreground truncate text-xs'>
                      {model.vendorId} · {model.capability}
                      {model.featured ? ' · featured' : ''}
                    </div>
                  </div>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    onClick={() => openForm(model)}
                    aria-label={t('Edit')}
                  >
                    <Pencil className='size-3.5' />
                  </Button>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    onClick={() => props.onDelete(model.id)}
                    aria-label={t('Delete')}
                    className='text-destructive hover:text-destructive'
                  >
                    <Trash2 className='size-3.5' />
                  </Button>
                </div>
              ))}
            </div>
          </div>
        )}

        {isFormMode && (
          <form onSubmit={handleSubmit} className='space-y-4'>
            <div className='grid gap-3 sm:grid-cols-2'>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-name'>{t('Model name')}</Label>
                <Input id='ms-name' {...form.register('name')} />
                {form.formState.errors.name && (
                  <p className='text-destructive text-xs'>
                    {form.formState.errors.name.message}
                  </p>
                )}
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-vendor'>{t('Provider')}</Label>
                <select
                  id='ms-vendor'
                  {...form.register('vendorId')}
                  className='border-input bg-background h-8 w-full rounded-lg border px-2 text-sm'
                >
                  {MOCK_VENDORS.map((vendor) => (
                    <option key={vendor.id} value={vendor.id}>
                      {vendor.name}
                    </option>
                  ))}
                </select>
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-capability'>{t('Capability')}</Label>
                <select
                  id='ms-capability'
                  {...form.register('capability')}
                  className='border-input bg-background h-8 w-full rounded-lg border px-2 text-sm'
                >
                  <option value='text'>{t('Text generation')}</option>
                  <option value='image'>{t('Image generation')}</option>
                  <option value='audio'>{t('Audio generation')}</option>
                  <option value='video'>{t('Video generation')}</option>
                </select>
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-billing'>{t('Billing mode')}</Label>
                <select
                  id='ms-billing'
                  {...form.register('billingMode')}
                  className='border-input bg-background h-8 w-full rounded-lg border px-2 text-sm'
                >
                  <option value='pay-as-you-go'>{t('Pay as you go')}</option>
                  <option value='tiered'>{t('Tiered pricing')}</option>
                  <option value='per-call'>{t('Per call')}</option>
                </select>
              </div>
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='ms-description'>{t('Description')}</Label>
              <Textarea
                id='ms-description'
                rows={3}
                {...form.register('description')}
              />
              {form.formState.errors.description && (
                <p className='text-destructive text-xs'>
                  {form.formState.errors.description.message}
                </p>
              )}
            </div>

            <div className='grid gap-3 sm:grid-cols-2'>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-tags'>{t('Tags (comma separated)')}</Label>
                <Input id='ms-tags' {...form.register('tags')} />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-discount'>{t('Discount')}</Label>
                <Input id='ms-discount' {...form.register('discount')} />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-input'>
                  {t('Official reference input price')}
                </Label>
                <Input id='ms-input' {...form.register('inputPrice')} />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-output'>
                  {t('Official reference output price')}
                </Label>
                <Input id='ms-output' {...form.register('outputPrice')} />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ms-percall'>{t('Per-call price')}</Label>
                <Input id='ms-percall' {...form.register('perCallPrice')} />
              </div>
            </div>

            <div className='border-border/70 space-y-3 rounded-lg border p-3'>
              <label className='flex items-center gap-2 text-sm font-medium'>
                <input
                  type='checkbox'
                  {...form.register('featured')}
                  className='size-4'
                />
                {t('Show in Featured Models')}
              </label>
              <div className='grid gap-3 sm:grid-cols-2'>
                <div className='space-y-1.5'>
                  <Label htmlFor='ms-highlights'>
                    {t('Highlights (comma separated)')}
                  </Label>
                  <Input id='ms-highlights' {...form.register('highlights')} />
                </div>
                <div className='space-y-1.5'>
                  <Label htmlFor='ms-success'>
                    {t('Platform success rate')}
                  </Label>
                  <Input id='ms-success' {...form.register('successRate')} />
                </div>
                <div className='space-y-1.5'>
                  <Label htmlFor='ms-featured-input'>
                    {t('Current input price / 1M')}
                  </Label>
                  <Input
                    id='ms-featured-input'
                    {...form.register('featuredInput')}
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label htmlFor='ms-featured-output'>
                    {t('Current output price / 1M')}
                  </Label>
                  <Input
                    id='ms-featured-output'
                    {...form.register('featuredOutput')}
                  />
                </div>
              </div>
            </div>

            <div className='flex justify-end gap-2'>
              <Button type='button' variant='outline' onClick={closeForm}>
                {t('Cancel')}
              </Button>
              <Button type='submit'>{t('Save')}</Button>
            </div>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

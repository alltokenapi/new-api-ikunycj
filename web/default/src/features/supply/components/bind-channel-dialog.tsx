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
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { createSupplyBinding } from '../api'
import { getErrorMessage } from '../format'
import { supplyQueryKeys } from '../hooks'
import type { SupplyCatalogChannel } from '../types'

type BindChannelDialogProps = {
  upstreamId: number
  channel: SupplyCatalogChannel
  onClose: () => void
}

function parseOptionalId(raw: string): number {
  const value = raw.trim()
  if (!value) return 0
  const parsed = Number(value)
  if (!Number.isInteger(parsed) || parsed < 0) return Number.NaN
  return parsed
}

export function BindChannelDialog(props: BindChannelDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [localChannelId, setLocalChannelId] = useState('')
  const [supplierUserId, setSupplierUserId] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const handleSubmit = async () => {
    const localId = parseOptionalId(localChannelId)
    const supplierId = parseOptionalId(supplierUserId)
    if (Number.isNaN(localId) || Number.isNaN(supplierId)) {
      toast.error(t('Please enter a valid number'))
      return
    }
    setSubmitting(true)
    try {
      const res = await createSupplyBinding({
        upstream_id: props.upstreamId,
        remote_id: props.channel.remote_id,
        local_channel_id: localId,
        supplier_user_id: supplierId,
      })
      if (res.success) {
        toast.success(t('Channel bound'))
        await queryClient.invalidateQueries({
          queryKey: supplyQueryKeys.all,
        })
        props.onClose()
      } else {
        toast.error(res.message || t('Operation failed'))
      }
    } catch (error) {
      toast.error(getErrorMessage(error, t('Operation failed')))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !submitting) props.onClose()
      }}
      title={t('Bind Channel')}
      description={
        <span>
          {props.channel.name} (#{props.channel.remote_id})
        </span>
      }
      footer={
        <>
          <Button
            variant='outline'
            disabled={submitting}
            onClick={props.onClose}
          >
            {t('Cancel')}
          </Button>
          <Button disabled={submitting} onClick={handleSubmit}>
            {t('Bind')}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <div className='space-y-2'>
          <Label htmlFor='bind-local-channel-id'>
            {t('Local Channel ID')} ({t('Optional')})
          </Label>
          <Input
            id='bind-local-channel-id'
            inputMode='numeric'
            value={localChannelId}
            onChange={(event) => setLocalChannelId(event.target.value)}
            placeholder={t('Local Channel ID')}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='bind-supplier-user-id'>
            {t('Supplier User ID')} ({t('Optional')})
          </Label>
          <Input
            id='bind-supplier-user-id'
            inputMode='numeric'
            value={supplierUserId}
            onChange={(event) => setSupplierUserId(event.target.value)}
            placeholder={t('Supplier User ID')}
          />
        </div>
      </div>
    </Dialog>
  )
}

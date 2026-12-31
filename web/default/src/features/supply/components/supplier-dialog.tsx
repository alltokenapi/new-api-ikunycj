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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { useDebounce } from '@/hooks'

import { searchSupplyUsers, upsertSupplySupplier } from '../api'
import { getErrorMessage } from '../format'
import { supplyQueryKeys } from '../hooks'
import type { SupplySupplier, SupplyUserOption } from '../types'

type SupplierDialogProps = {
  supplier?: SupplySupplier
  onClose: () => void
}

function parseUserId(raw: string): number {
  const value = raw.trim()
  if (!value) return 0
  const parsed = Number(value)
  if (!Number.isInteger(parsed) || parsed <= 0) return Number.NaN
  return parsed
}

function userOptionLabel(user: SupplyUserOption): string {
  const name = user.display_name
    ? `${user.display_name} (${user.username})`
    : user.username
  return `${name} #${user.id}`
}

export function SupplierDialog(props: SupplierDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const editing = Boolean(props.supplier)

  const [userIdInput, setUserIdInput] = useState(() =>
    props.supplier ? String(props.supplier.user_id) : ''
  )
  const [remark, setRemark] = useState(() => props.supplier?.remark ?? '')
  const [keyword, setKeyword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const debouncedKeyword = useDebounce(keyword.trim(), 300)

  const searchQuery = useQuery({
    queryKey: ['supply', 'user-search', debouncedKeyword],
    queryFn: () => searchSupplyUsers(debouncedKeyword),
    enabled: !editing && debouncedKeyword.length > 0,
  })
  const candidates = searchQuery.data?.data?.items ?? []

  const handleSubmit = async () => {
    const userId = parseUserId(userIdInput)
    if (Number.isNaN(userId) || userId <= 0) {
      toast.error(t('Please enter a valid number'))
      return
    }
    setSubmitting(true)
    try {
      const res = await upsertSupplySupplier({
        user_id: userId,
        remark: remark.trim(),
      })
      if (res.success) {
        toast.success(t(editing ? 'Supplier updated' : 'Supplier saved'))
        await queryClient.invalidateQueries({
          queryKey: supplyQueryKeys.suppliers,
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

  const renderUserCandidates = () => {
    if (searchQuery.isLoading) {
      return (
        <div className='text-muted-foreground px-2 py-1 text-xs'>
          {t('Loading...')}
        </div>
      )
    }
    if (candidates.length === 0) {
      return (
        <div className='text-muted-foreground px-2 py-1 text-xs'>
          {t('No data')}
        </div>
      )
    }
    return candidates.map((user) => (
      <Button
        key={user.id}
        type='button'
        variant={String(user.id) === userIdInput.trim() ? 'secondary' : 'ghost'}
        size='sm'
        className='h-auto w-full justify-start py-1.5 font-normal'
        onClick={() => setUserIdInput(String(user.id))}
      >
        {userOptionLabel(user)}
      </Button>
    ))
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !submitting) props.onClose()
      }}
      title={t(editing ? 'Edit Supplier' : 'Add Supplier')}
      description={
        editing && props.supplier ? (
          <span>
            {props.supplier.username || `#${props.supplier.user_id}`} (
            {t('User ID')}: {props.supplier.user_id})
          </span>
        ) : (
          t('Select a user as a supplier')
        )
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
          <Button disabled={submitting} onClick={() => void handleSubmit()}>
            {t('Save')}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <div className='space-y-2'>
          <Label htmlFor='supplier-user-id'>{t('User ID')}</Label>
          <Input
            id='supplier-user-id'
            inputMode='numeric'
            value={userIdInput}
            disabled={editing}
            onChange={(event) => setUserIdInput(event.target.value)}
            placeholder={t('User ID')}
          />
        </div>

        {!editing ? (
          <div className='space-y-2'>
            <Label htmlFor='supplier-user-search'>{t('Search Users')}</Label>
            <Input
              id='supplier-user-search'
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
              placeholder={t('Search Users')}
            />
            {debouncedKeyword.length > 0 ? (
              <div className='max-h-48 space-y-1 overflow-auto rounded-lg border p-1'>
                {renderUserCandidates()}
              </div>
            ) : null}
          </div>
        ) : null}

        <div className='space-y-2'>
          <Label htmlFor='supplier-remark'>
            {t('Remark')} ({t('Optional')})
          </Label>
          <Textarea
            id='supplier-remark'
            value={remark}
            onChange={(event) => setRemark(event.target.value)}
            maxLength={255}
            placeholder={t('Remark')}
          />
        </div>
      </div>
    </Dialog>
  )
}

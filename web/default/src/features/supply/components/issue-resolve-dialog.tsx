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
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Textarea } from '@/components/ui/textarea'

import { resolveSupplyUsageIssue } from '../api'
import {
  SUPPLY_ISSUE_ACTIONS,
  SUPPLY_ISSUE_RESOLVE_HINTS,
  parseIssueDetail,
} from '../constants'
import { formatIssueDetail, getErrorMessage } from '../format'
import { supplyQueryKeys } from '../hooks'
import type { SupplyUsageIssue } from '../types'

type IssueResolveDialogProps = {
  issue: SupplyUsageIssue
  onClose: () => void
}

function getInitialAction(issue: SupplyUsageIssue): string {
  if (issue.kind === 'unit_change' && issue.cur_per_unit <= 0) return 'close'
  return 'confirm'
}

export function IssueResolveDialog(props: IssueResolveDialogProps) {
  const issue = props.issue
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [action, setAction] = useState(() => getInitialAction(issue))
  const [note, setNote] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const detail = parseIssueDetail(issue.detail)
  const cannotAdopt = issue.kind === 'unit_change' && issue.cur_per_unit <= 0
  const hintKey =
    SUPPLY_ISSUE_RESOLVE_HINTS[issue.kind] ?? SUPPLY_ISSUE_RESOLVE_HINTS.unbound

  const handleSubmit = async () => {
    setSubmitting(true)
    try {
      const res = await resolveSupplyUsageIssue(issue.id, {
        action,
        note: note.trim(),
      })
      if (res.success) {
        toast.success(t('Issue resolved'))
        if (res.data?.upstream_mode === 'paused') {
          toast.info(t('Upstream paused'))
        }
        await queryClient.invalidateQueries({ queryKey: supplyQueryKeys.all })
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
      title={t('Resolve Issue')}
      description={
        <span className='flex flex-wrap items-center gap-2'>
          <span>#{issue.id}</span>
          <span>{formatIssueDetail(issue, t)}</span>
          {issue.kind === 'unit_change' && detail.raw ? (
            <span className='font-mono'>{detail.raw}</span>
          ) : null}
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
            {t('Submit')}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <Alert>
          <AlertDescription>{t(hintKey)}</AlertDescription>
        </Alert>
        <div className='space-y-2'>
          <Label>{t('Action')}</Label>
          <RadioGroup
            value={action}
            onValueChange={(value) => {
              if (value) setAction(value)
            }}
            className='grid gap-2 sm:grid-cols-3'
          >
            {SUPPLY_ISSUE_ACTIONS.map((option) => {
              const isDisabled =
                cannotAdopt &&
                (option.value === 'confirm' || option.value === 'reset')
              return (
                <Label
                  key={option.value}
                  htmlFor={`issue-action-${option.value}`}
                  className='has-data-[checked]:border-primary has-data-[checked]:ring-primary/20 flex cursor-pointer items-center gap-2 rounded-lg border p-2.5 font-normal has-data-disabled:cursor-not-allowed has-data-disabled:opacity-50'
                >
                  <RadioGroupItem
                    id={`issue-action-${option.value}`}
                    value={option.value}
                    disabled={isDisabled}
                  />
                  {t(option.labelKey)}
                </Label>
              )
            })}
          </RadioGroup>
        </div>
        <div className='space-y-2'>
          <Label htmlFor='issue-resolve-note'>
            {t('Note')} ({t('Optional')})
          </Label>
          <Textarea
            id='issue-resolve-note'
            value={note}
            onChange={(event) => setNote(event.target.value)}
            maxLength={512}
            placeholder={t('Note')}
          />
        </div>
      </div>
    </Dialog>
  )
}

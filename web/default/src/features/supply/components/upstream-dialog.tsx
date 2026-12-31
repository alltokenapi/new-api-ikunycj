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
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'

import {
  type SupplyUpstreamUpsertPayload,
  createSupplyUpstream,
  updateSupplyUpstream,
} from '../api'
import { SUPPLY_MODE_OPTIONS } from '../constants'
import { getErrorMessage } from '../format'
import { supplyQueryKeys } from '../hooks'
import type { SupplyChannelSetting, SupplyUpstream } from '../types'

type UpstreamDialogProps = {
  upstream?: SupplyUpstream
  encryptReady?: boolean
  onClose: () => void
}

function parseChannelSetting(raw: string): SupplyChannelSetting {
  if (!raw) return {}
  try {
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') {
      return parsed as SupplyChannelSetting
    }
  } catch {
    // Invalid stored JSON: treat as empty setting.
  }
  return {}
}

function parseNonNegativeInt(raw: string): number {
  const value = raw.trim()
  if (!value) return 0
  const parsed = Number(value)
  if (!Number.isInteger(parsed) || parsed < 0) return Number.NaN
  return parsed
}

export function UpstreamDialog(props: UpstreamDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const editing = Boolean(props.upstream)
  const initialSetting = useMemo(
    () => parseChannelSetting(props.upstream?.default_channel_setting ?? ''),
    [props.upstream?.default_channel_setting]
  )

  const [name, setName] = useState(props.upstream?.name ?? '')
  const [endpoint, setEndpoint] = useState(props.upstream?.endpoint ?? '')
  const [token, setToken] = useState('')
  const [userIdHeader, setUserIdHeader] = useState(() =>
    props.upstream && props.upstream.user_id_header > 0
      ? String(props.upstream.user_id_header)
      : ''
  )
  const [minInterval, setMinInterval] = useState(() =>
    props.upstream ? String(props.upstream.min_interval_seconds) : '0'
  )
  const [mode, setMode] = useState(props.upstream?.mode ?? 'open')
  const [remark, setRemark] = useState(props.upstream?.remark ?? '')
  const [proxy, setProxy] = useState(
    typeof initialSetting.proxy === 'string' ? initialSetting.proxy : ''
  )
  const [forceFormat, setForceFormat] = useState(
    initialSetting.force_format === true
  )
  const [thinkingToContent, setThinkingToContent] = useState(
    initialSetting.thinking_to_content === true
  )
  const [passThroughBody, setPassThroughBody] = useState(
    initialSetting.pass_through_body_enabled === true
  )
  const [submitting, setSubmitting] = useState(false)

  const modeItems = useMemo(
    () =>
      SUPPLY_MODE_OPTIONS.map((option) => ({
        value: option.value,
        label: t(option.labelKey),
      })),
    [t]
  )
  const modeLabel =
    modeItems.find((item) => item.value === mode)?.label ?? t('Open')

  const handleSubmit = async () => {
    const trimmedName = name.trim()
    const trimmedEndpoint = endpoint.trim()
    const trimmedToken = token.trim()
    if (!trimmedName) {
      toast.error(t('Name is required'))
      return
    }
    if (!editing && !trimmedEndpoint) {
      toast.error(t('Endpoint is required'))
      return
    }
    if (!editing && !trimmedToken) {
      toast.error(t('Token is required'))
      return
    }
    const userIdHeaderValue = parseNonNegativeInt(userIdHeader)
    const minIntervalValue = parseNonNegativeInt(minInterval)
    if (
      Number.isNaN(userIdHeaderValue) ||
      Number.isNaN(minIntervalValue) ||
      minIntervalValue > 86400
    ) {
      toast.error(t('Please enter a valid number'))
      return
    }

    const setting: SupplyChannelSetting = {}
    if (proxy.trim()) setting.proxy = proxy.trim()
    if (forceFormat) setting.force_format = true
    if (thinkingToContent) setting.thinking_to_content = true
    if (passThroughBody) setting.pass_through_body_enabled = true

    const payload: SupplyUpstreamUpsertPayload = {
      name: trimmedName,
      endpoint: trimmedEndpoint,
      auth_type: 'token',
      user_id_header: userIdHeaderValue,
      min_interval_seconds: minIntervalValue,
      mode,
      remark: remark.trim(),
    }
    if (trimmedToken) payload.token = trimmedToken
    if (editing || Object.keys(setting).length > 0) {
      payload.default_channel_setting = setting
    }

    setSubmitting(true)
    try {
      const res = props.upstream
        ? await updateSupplyUpstream(props.upstream.id, payload)
        : await createSupplyUpstream(payload)
      if (res.success) {
        toast.success(t(editing ? 'Upstream updated' : 'Upstream created'))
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

  const encryptionWarning =
    !editing && props.encryptReady === false ? (
      <p className='text-destructive text-xs'>
        {t(
          'Saving upstream credentials requires SUPPLY_ENCRYPTION_KEY (or CRYPTO_SECRET / SESSION_SECRET).'
        )}
      </p>
    ) : null

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !submitting) props.onClose()
      }}
      title={t(editing ? 'Edit Upstream' : 'Add Upstream')}
      description={
        props.upstream
          ? `${props.upstream.name} (#${props.upstream.id})`
          : t('Connect to an upstream new-api instance with its access token.')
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
          <Label htmlFor='upstream-name'>{t('Name')}</Label>
          <Input
            id='upstream-name'
            value={name}
            maxLength={128}
            onChange={(event) => setName(event.target.value)}
            placeholder={t('Name')}
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='upstream-endpoint'>{t('Endpoint')}</Label>
          <Input
            id='upstream-endpoint'
            value={endpoint}
            onChange={(event) => setEndpoint(event.target.value)}
            placeholder='https://upstream.example.com'
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='upstream-token'>{t('Access Token')}</Label>
          <Input
            id='upstream-token'
            type='password'
            autoComplete='off'
            value={token}
            onChange={(event) => setToken(event.target.value)}
            placeholder={
              editing
                ? t('Leave empty to keep current token')
                : t('Access Token')
            }
          />
          {editing && props.upstream?.token_hint ? (
            <p className='text-muted-foreground text-xs'>
              {t('Token')}: ••••{props.upstream.token_hint}
            </p>
          ) : null}
          {encryptionWarning}
        </div>

        <div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
          <div className='space-y-2'>
            <Label htmlFor='upstream-user-id-header'>
              {t('User ID Header')} ({t('Optional')})
            </Label>
            <Input
              id='upstream-user-id-header'
              inputMode='numeric'
              value={userIdHeader}
              onChange={(event) => setUserIdHeader(event.target.value)}
              placeholder='0'
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='upstream-min-interval'>
              {t('Min Interval (seconds)')}
            </Label>
            <Input
              id='upstream-min-interval'
              inputMode='numeric'
              value={minInterval}
              onChange={(event) => setMinInterval(event.target.value)}
              placeholder='0'
            />
          </div>
        </div>

        <div className='space-y-2'>
          <Label htmlFor='upstream-mode'>{t('Mode')}</Label>
          <Select
            items={modeItems}
            value={mode}
            onValueChange={(value) => {
              if (value !== null) setMode(value)
            }}
          >
            <SelectTrigger id='upstream-mode' className='w-full'>
              <SelectValue>{modeLabel}</SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {modeItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-2'>
          <Label htmlFor='upstream-remark'>
            {t('Remark')} ({t('Optional')})
          </Label>
          <Textarea
            id='upstream-remark'
            value={remark}
            maxLength={255}
            onChange={(event) => setRemark(event.target.value)}
            placeholder={t('Remark')}
          />
        </div>

        <div className='space-y-3 rounded-lg border p-3'>
          <div className='text-sm font-medium'>
            {t('Default Channel Setting')} ({t('Optional')})
          </div>
          <div className='space-y-2'>
            <Label htmlFor='upstream-proxy'>{t('Proxy')}</Label>
            <Input
              id='upstream-proxy'
              value={proxy}
              onChange={(event) => setProxy(event.target.value)}
              placeholder='http://host:port or socks5://host:port'
            />
          </div>
          <div className='flex items-center gap-2'>
            <Checkbox
              id='upstream-force-format'
              checked={forceFormat}
              onCheckedChange={(value) => setForceFormat(value === true)}
            />
            <Label htmlFor='upstream-force-format'>{t('Force Format')}</Label>
          </div>
          <div className='flex items-center gap-2'>
            <Checkbox
              id='upstream-thinking-to-content'
              checked={thinkingToContent}
              onCheckedChange={(value) => setThinkingToContent(value === true)}
            />
            <Label htmlFor='upstream-thinking-to-content'>
              {t('Thinking To Content')}
            </Label>
          </div>
          <div className='flex items-center gap-2'>
            <Checkbox
              id='upstream-pass-through-body'
              checked={passThroughBody}
              onCheckedChange={(value) => setPassThroughBody(value === true)}
            />
            <Label htmlFor='upstream-pass-through-body'>
              {t('Pass Through Body Enabled')}
            </Label>
          </div>
        </div>
      </div>
    </Dialog>
  )
}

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
import { Copy, Info, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type {
  BillingMode,
  ModelSquareEndpoint,
  ModelSquareModel,
  ModelSquareVendor,
} from '../types'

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

const SAMPLE_LANGUAGES = ['cURL', 'Python', 'TypeScript', 'JavaScript'] as const
type SampleLanguage = (typeof SAMPLE_LANGUAGES)[number]

const DEFAULT_ENDPOINTS: ModelSquareEndpoint[] = [
  { provider: 'openai', path: '/v1/chat/completions', method: 'POST' },
]

function buildSampleCode(
  language: SampleLanguage,
  modelName: string,
  endpointPath: string
): string {
  const url = `https://platform.dataeyes.ai${endpointPath}`
  if (language === 'cURL') {
    return `curl ${url} \\
  -H "Authorization: Bearer $API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "${modelName}",
    "content": [
      { "type": "text", "text": "一只猫在花园里弹钢琴 --ratio 16:9 --duration 5" }
    ]
  }'`
  }
  if (language === 'Python') {
    return `import requests

response = requests.post(
    "${url}",
    headers={
        "Authorization": "Bearer $API_KEY",
        "Content-Type": "application/json",
    },
    json={
        "model": "${modelName}",
        "content": [
            {"type": "text", "text": "一只猫在花园里弹钢琴 --ratio 16:9 --duration 5"}
        ],
    },
)
print(response.json())`
  }
  if (language === 'TypeScript') {
    return `const response = await fetch("${url}", {
  method: "POST",
  headers: {
    Authorization: "Bearer $API_KEY",
    "Content-Type": "application/json",
  },
  body: JSON.stringify({
    model: "${modelName}",
    content: [
      { type: "text", text: "一只猫在花园里弹钢琴 --ratio 16:9 --duration 5" },
    ],
  }),
})
console.log(await response.json())`
  }
  return `const response = await fetch("${url}", {
  method: "POST",
  headers: {
    Authorization: "Bearer $API_KEY",
    "Content-Type": "application/json",
  },
  body: JSON.stringify({
    model: "${modelName}",
    content: [
      { type: "text", text: "一只猫在花园里弹钢琴 --ratio 16:9 --duration 5" },
    ],
  }),
})
console.log(await response.json())`
}

export interface ModelDetailDrawerProps {
  model: ModelSquareModel | null
  vendor?: ModelSquareVendor
  onClose: () => void
}

export function ModelDetailDrawer(props: ModelDetailDrawerProps) {
  const { t } = useTranslation()
  const { copyToClipboard } = useCopyToClipboard()
  const [tab, setTab] = useState<'overview' | 'api'>('overview')
  const [language, setLanguage] = useState<SampleLanguage>('cURL')

  useEffect(() => {
    setTab('overview')
    setLanguage('cURL')
  }, [props.model?.id])

  if (!props.model) return null

  const model = props.model
  const detail = model.detail
  const endpoints = detail?.endpoints?.length
    ? detail.endpoints
    : DEFAULT_ENDPOINTS
  const description = detail?.longDescription || model.description
  const sampleCode = buildSampleCode(
    language,
    model.name,
    endpoints[0]?.path || '/v1/chat/completions'
  )

  return (
    <div className='fixed inset-0 z-50 flex justify-end'>
      <div
        className='bg-black/20 absolute inset-0 backdrop-blur-[2px]'
        onClick={props.onClose}
        aria-hidden
      />
      <div className='bg-background relative h-full w-full max-w-[760px] overflow-y-auto shadow-2xl'>
        <div className='flex items-start gap-3 px-6 pt-5 pb-3'>
          <span className='mt-0.5 flex size-7 shrink-0 items-center justify-center'>
            {props.vendor?.icon ? (
              getLobeIcon(props.vendor.icon, 28)
            ) : (
              <span className='bg-muted size-6 rounded-full' />
            )}
          </span>
          <h2 className='text-foreground min-w-0 flex-1 truncate text-xl font-bold tracking-tight'>
            {model.name}
          </h2>
          <button
            type='button'
            onClick={() => copyToClipboard(model.name)}
            className='text-muted-foreground hover:text-foreground mt-1 shrink-0'
            aria-label={t('Copy model name')}
          >
            <Copy className='size-4' />
          </button>
          <button
            type='button'
            onClick={props.onClose}
            className='text-muted-foreground hover:text-foreground mt-1 shrink-0'
            aria-label={t('Close')}
          >
            <X className='size-5' />
          </button>
        </div>

        <div className='border-border/70 flex gap-6 border-b px-6'>
          <button
            type='button'
            onClick={() => setTab('overview')}
            className={cn(
              'relative pb-2.5 text-sm font-medium transition-colors',
              tab === 'overview'
                ? 'text-blue-600 after:absolute after:inset-x-0 after:-bottom-px after:h-0.5 after:bg-blue-600'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {t('Overview')}
          </button>
          <button
            type='button'
            onClick={() => setTab('api')}
            className={cn(
              'relative pb-2.5 text-sm font-medium transition-colors',
              tab === 'api'
                ? 'text-blue-600 after:absolute after:inset-x-0 after:-bottom-px after:h-0.5 after:bg-blue-600'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {'</> API'}
          </button>
        </div>

        <div className='space-y-5 px-6 py-4'>
          {tab === 'overview' && (
            <>
              <div>
                <p className='text-foreground/90 text-sm leading-relaxed'>
                  {description}
                </p>
                <div className='mt-3 flex items-center justify-end gap-1.5'>
                  <span
                    className={cn(
                      'rounded px-1.5 py-0.5 text-[11px] font-medium',
                      BILLING_MODE_CLASSES[model.billingMode]
                    )}
                  >
                    {t(BILLING_MODE_LABELS[model.billingMode])}
                  </span>
                  {model.discount && (
                    <span className='rounded bg-violet-50 px-1.5 py-0.5 text-[11px] font-medium text-violet-600 dark:bg-violet-500/10 dark:text-violet-400'>
                      {model.discount}
                    </span>
                  )}
                </div>
              </div>

              <section>
                <h3 className='mb-2 flex items-center gap-2 text-sm font-semibold'>
                  <span className='h-3.5 w-0.5 rounded bg-blue-500' />
                  {t('API Endpoints')}
                  <span className='text-muted-foreground/70 text-[11px] font-normal'>
                    {t('Endpoint information supported by the model')}
                  </span>
                </h3>
                <div className='space-y-1.5'>
                  {endpoints.map((endpoint) => (
                    <div
                      key={`${endpoint.provider}-${endpoint.path}-${endpoint.method}`}
                      className='border-border/60 flex items-center justify-between rounded-lg border px-3 py-2'
                    >
                      <span className='flex items-center gap-2 text-xs'>
                        <span className='size-1.5 rounded-full bg-emerald-500' />
                        <span className='font-medium'>{endpoint.provider}:</span>
                        <span className='text-muted-foreground font-mono'>
                          {endpoint.path}
                        </span>
                      </span>
                      <span className='text-muted-foreground text-[11px] font-medium'>
                        {endpoint.method}
                      </span>
                    </div>
                  ))}
                </div>
              </section>

              <section>
                <h3 className='mb-2 flex items-center gap-2 text-sm font-semibold'>
                  <span className='h-3.5 w-0.5 rounded bg-blue-500' />
                  {t('Group Pricing')}
                  <span className='text-muted-foreground/70 text-[11px] font-normal'>
                    {t('Pricing information for different user groups')}
                  </span>
                </h3>

                {detail && (
                  <div className='mb-2 space-y-1.5 text-xs'>
                    <div className='text-muted-foreground'>
                      {t('Stable-first automatic call order:')}
                    </div>
                    <div className='flex flex-wrap items-center gap-1.5'>
                      {detail.stableOrder.map((group, index) => (
                        <span
                          key={group}
                          className='flex items-center gap-1.5'
                        >
                          {index > 0 && (
                            <span className='text-muted-foreground'>→</span>
                          )}
                          <span className='bg-muted rounded px-1.5 py-0.5 text-[11px]'>
                            {group}
                          </span>
                        </span>
                      ))}
                    </div>
                    <div className='text-muted-foreground pt-1'>
                      {t('Price-first automatic call order:')}
                    </div>
                    <div className='flex flex-wrap items-center gap-1.5'>
                      {detail.priceOrder.map((group, index) => (
                        <span
                          key={group}
                          className='flex items-center gap-1.5'
                        >
                          {index > 0 && (
                            <span className='text-muted-foreground'>→</span>
                          )}
                          <span className='bg-muted rounded px-1.5 py-0.5 text-[11px]'>
                            {group}
                          </span>
                        </span>
                      ))}
                    </div>
                  </div>
                )}

                {detail && detail.pricing.length > 0 && (
                  <div className='border-border/60 overflow-hidden rounded-lg border'>
                    <table className='w-full text-xs'>
                      <thead className='bg-muted/60 text-muted-foreground'>
                        <tr>
                          <th className='px-3 py-2 text-left font-medium'>
                            {t('Group')}
                          </th>
                          <th className='px-3 py-2 text-left font-medium'>
                            {t('Discount')}
                          </th>
                          <th className='px-3 py-2 text-left font-medium'>
                            {t('Billing type')}
                          </th>
                          <th className='px-3 py-2 text-right font-medium'>
                            {t('Input/M')}
                          </th>
                          <th className='px-3 py-2 text-right font-medium'>
                            {t('Output/M')}
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {detail.pricing.map((row) => (
                          <tr
                            key={row.groupName}
                            className='border-border/50 border-t'
                          >
                            <td className='px-3 py-2.5'>
                              <div className='font-medium'>
                                {row.groupName}
                              </div>
                              {row.note && (
                                <div className='text-muted-foreground/70 mt-0.5 text-[11px]'>
                                  {row.note}
                                </div>
                              )}
                            </td>
                            <td className='px-3 py-2.5'>
                              {row.discount ? (
                                <span className='rounded bg-violet-50 px-1.5 py-0.5 text-[11px] font-medium text-violet-600 dark:bg-violet-500/10 dark:text-violet-400'>
                                  {row.discount}
                                </span>
                              ) : (
                                <span className='text-muted-foreground'>—</span>
                              )}
                            </td>
                            <td className='px-3 py-2.5'>
                              <span
                                className={cn(
                                  'rounded px-1.5 py-0.5 text-[11px] font-medium',
                                  BILLING_MODE_CLASSES[row.billingMode]
                                )}
                              >
                                {t(BILLING_MODE_LABELS[row.billingMode])}
                              </span>
                            </td>
                            <td className='px-3 py-2.5 text-right font-mono'>
                              {row.input ?? '—'}
                            </td>
                            <td className='px-3 py-2.5 text-right font-mono'>
                              {row.output ?? '—'}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                <p className='text-muted-foreground mt-3 text-[11px]'>
                  {t('For large-volume purchases, contact sales for better pricing')}
                </p>
              </section>
            </>
          )}

          {tab === 'api' && (
            <>
              <section>
                <h3 className='mb-2 flex items-center gap-2 text-sm font-semibold'>
                  <span className='h-3.5 w-0.5 rounded bg-blue-500' />
                  {t('Call Example')}
                </h3>
                <div className='mb-2 flex flex-wrap items-center justify-between gap-2'>
                  <span className='bg-muted rounded px-2 py-1 text-xs font-medium'>
                    OpenAI
                  </span>
                  <div className='bg-muted flex rounded-lg p-0.5 text-xs'>
                    {SAMPLE_LANGUAGES.map((item) => (
                      <button
                        key={item}
                        type='button'
                        onClick={() => setLanguage(item)}
                        className={cn(
                          'rounded-md px-2 py-1 transition-colors',
                          language === item
                            ? 'bg-background text-foreground shadow-sm'
                            : 'text-muted-foreground hover:text-foreground'
                        )}
                      >
                        {item}
                      </button>
                    ))}
                  </div>
                </div>

                <div className='overflow-hidden rounded-lg bg-zinc-950 text-zinc-100'>
                  <div className='flex items-center justify-between border-b border-zinc-800 px-3 py-2'>
                    <div className='flex items-center gap-1.5'>
                      <span className='size-2.5 rounded-full bg-red-500' />
                      <span className='size-2.5 rounded-full bg-amber-400' />
                      <span className='size-2.5 rounded-full bg-emerald-500' />
                    </div>
                    <span className='text-[11px] text-zinc-400'>
                      {language} · OpenAI
                    </span>
                    <button
                      type='button'
                      onClick={() => copyToClipboard(sampleCode)}
                      className='inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] text-zinc-300 hover:bg-zinc-800'
                    >
                      <Copy className='size-3' />
                      {t('Copy')}
                    </button>
                  </div>
                  <pre className='overflow-x-auto p-4 font-mono text-xs leading-relaxed'>
                    <code>{sampleCode}</code>
                  </pre>
                </div>
              </section>

              <section>
                <h3 className='mb-2 flex items-center gap-2 text-sm font-semibold'>
                  <span className='h-3.5 w-0.5 rounded bg-blue-500' />
                  {t('Authentication')}
                </h3>
                <div className='flex gap-2 rounded-lg border border-amber-200 bg-amber-50 p-3 text-xs leading-relaxed text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-300'>
                  <Info className='mt-0.5 size-4 shrink-0' />
                  <p>
                    {t(
                      'All requests must carry an Authorization: Bearer <API_KEY> header. Anthropic-style endpoints also accept the api-key header. Generate an API Key on the Tokens page to authorize by model, group, IP, rate limit, and more.'
                    )}
                  </p>
                </div>
              </section>
            </>
          )}
        </div>

        <p className='text-muted-foreground px-6 pb-5 text-[11px]'>
          {t('For large-volume purchases, contact sales for better pricing')}
        </p>
      </div>
    </div>
  )
}

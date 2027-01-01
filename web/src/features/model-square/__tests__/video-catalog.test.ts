import assert from 'node:assert/strict'

import { test } from 'vitest'

import {
  filterByQuotaType,
  filterByVendor,
  filterByVendorsAndQuotaTypes,
} from '../../pricing/lib/filters'
import {
  getVideoPricing,
  videoRatesForGroup,
} from '../../pricing/lib/video-pricing'
import type { PricingModel } from '../../pricing/types'
import { getVideoCatalogEntry, toSquareModel } from '../lib/video-catalog'

const inputs = [
  ['wan3.0', 'Alibaba', 'Wan3', '0.050'],
  ['wan3.0-video-prime', 'Alibaba', 'Wan3 Prime', '0.068'],
  ['wan3.0-video-nsfw', 'Alibaba', 'Wan3 NSFW', '0.050'],
  ['wan3.0-video-prime-nsfw', 'Alibaba', 'Wan3 Prime NSFW', '0.068'],
  [
    'dreamina-seedance-2-5-260628',
    'BytePlus',
    'Dreamina-Seedance-2.5',
    '10.70',
  ],
]
const models = inputs.map(
  ([model_name, vendor_name]) =>
    ({
      model_name,
      vendor_name,
      quota_type: 1,
    }) as PricingModel
)

test('each video card shows its own reference price and keeps the API ID', () => {
  models.forEach((model, i) => {
    const entry = getVideoCatalogEntry(model.model_name)
    assert.equal(entry?.name, inputs[i][2])
    assert.equal(entry?.rate, inputs[i][3])
    assert.equal(toSquareModel(model).model_name, model.model_name)
  })
})

test('display aliases preserve vendor filters for all four Wan editions and overseas Seedance', () => {
  const square = models.map(toSquareModel)
  assert.deepEqual(
    filterByVendor(square, 'Alibaba').map((m) => m.display_name),
    inputs.slice(0, 4).map((row) => row[2])
  )
  assert.equal(
    filterByVendor(square, 'BytePlus')[0]?.display_name,
    'Dreamina-Seedance-2.5'
  )
})

test('video pricing filters distinguish seconds, tokens and ordinary fixed requests', () => {
  const fixed = { model_name: 'other', quota_type: 1 } as PricingModel
  const all = [...models, fixed]
  assert.deepEqual(filterByQuotaType(all, 'second'), models.slice(0, 4))
  assert.deepEqual(filterByQuotaType(all, 'token'), models.slice(4))
  assert.deepEqual(filterByQuotaType(all, 'request'), [fixed])
})

test('Seedance separates reference video rates at all resolutions and preserves group discounts', () => {
  const pricing = getVideoPricing(models[4])
  assert.ok(pricing)
  const rates = videoRatesForGroup(pricing, 0.2312, 1)
  assert.deepEqual(
    rates.map((row) => [row.resolution, row.rate, row.withVideo]),
    [
      ['480p', '10.70', '6.40'],
      ['720p', '10.70', '6.40'],
      ['1080p', '11.70', '7.00'],
      ['4K', '4.70', '2.90'],
    ]
  )
  assert.equal(videoRatesForGroup(pricing, 0.2312, 0.5)[1].withVideo, '3.2')
})

test('Wan and Prime NSFW follow their respective base rates and a zero group ratio stays free', () => {
  for (const model of models.slice(0, 4)) {
    const pricing = getVideoPricing(model)
    assert.ok(pricing)
    const prime = model.model_name.includes('prime')
    const anchor = prime ? 0.068 : 0.05
    assert.deepEqual(
      videoRatesForGroup(pricing, anchor, 1).map((row) => row.rate),
      prime ? ['0.068', '0.140', '0.280'] : ['0.050', '0.100', '0.200']
    )
    assert.equal(videoRatesForGroup(pricing, anchor, 0)[1].rate, '0')
  }
})

test('missing vendor metadata falls back to the video catalog without overriding a configured vendor', () => {
  const model = models[4]
  assert.equal(
    toSquareModel({ ...model, vendor_name: undefined }).vendor_name,
    'BytePlus'
  )
  assert.equal(
    toSquareModel({ ...model, vendor_name: 'Custom' }).vendor_name,
    'Custom'
  )
})

test('selecting both vendors returns both families and a second filter narrows the result', () => {
  const vendors = ['Alibaba', 'BytePlus']
  assert.deepEqual(filterByVendorsAndQuotaTypes(models, vendors, []), models)
  assert.deepEqual(
    filterByVendorsAndQuotaTypes(models, vendors, ['token']),
    models.slice(4)
  )
  assert.deepEqual(
    filterByVendorsAndQuotaTypes(models, ['BytePlus'], ['second']),
    []
  )
})

test('a plugin quote for a Wan ID keeps its task price and category', () => {
  const plugin: PricingModel = {
    ...models[0],
    billing_mode: 'tiered_expr',
    billing_expr: 'u("seconds") * 0.42',
    billing_usage_schema: { seconds: { type: 'number', unit: 'second' } },
  }
  assert.equal(getVideoPricing(plugin), undefined)
  assert.deepEqual(filterByQuotaType([plugin], 'task'), [plugin])
})

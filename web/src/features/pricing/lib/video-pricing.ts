import type { PricingModel } from '../types'

export type VideoRate = {
  resolution: string
  rate: string
  withVideo?: string
}

export type VideoPricing = {
  name: string
  vendor: 'Alibaba' | 'BytePlus'
  unit: 'USD / second' | 'USD / 1M tokens'
  basis: 'Video output' | 'No video input'
  source: string
  anchor: number
  rates: VideoRate[]
}

const wan: VideoPricing = {
  name: 'Wan3',
  vendor: 'Alibaba',
  unit: 'USD / second',
  basis: 'Video output',
  source: 'https://www.alibabacloud.com/help/en/model-studio/wan3-0-video',
  anchor: 0.05,
  rates: [
    { resolution: '480p', rate: '0.050' },
    { resolution: '720p', rate: '0.100' },
    { resolution: '1080p', rate: '0.200' },
  ],
}
const prime: VideoPricing = {
  ...wan,
  name: 'Wan3 Prime',
  source:
    'https://www.alibabacloud.com/help/en/model-studio/wan3-0-video-prime',
  anchor: 0.068,
  rates: [
    { resolution: '480p', rate: '0.068' },
    { resolution: '720p', rate: '0.140' },
    { resolution: '1080p', rate: '0.280' },
  ],
}
const seedance: VideoPricing = {
  name: 'Dreamina-Seedance-2.5',
  vendor: 'BytePlus',
  unit: 'USD / 1M tokens',
  basis: 'No video input',
  source:
    'https://console.byteplus.com/ark/region:ap-southeast-1/docs/model-pricing',
  // The backend scales these rates by the configured 720p estimate per second.
  anchor: 0.2312,
  rates: [
    { resolution: '480p', rate: '10.70', withVideo: '6.40' },
    { resolution: '720p', rate: '10.70', withVideo: '6.40' },
    { resolution: '1080p', rate: '11.70', withVideo: '7.00' },
    { resolution: '4K', rate: '4.70', withVideo: '2.90' },
  ],
}
export const videoPricing = new Map<string, VideoPricing>([
  ['wan3.0', wan],
  ['wan3.0-video', wan],
  ['wan3.0-video-prime', prime],
  ['wan3.0-video-nsfw', { ...wan, name: 'Wan3 NSFW' }],
  ['wan3.0-video-prime-nsfw', { ...prime, name: 'Wan3 Prime NSFW' }],
  ['dreamina-seedance-2-5-260628', seedance],
])

export function getVideoPricing(model: PricingModel) {
  if (
    model.quota_type !== 1 ||
    model.billing_mode === 'tiered_expr' ||
    model.price_unavailable ||
    model.billing_usage_schema ||
    model.billing_plugin_variants?.length ||
    model.ordinary_pricing
  ) {
    return undefined
  }
  return videoPricing.get(model.model_name)
}

export function videoRatesForGroup(
  pricing: VideoPricing,
  price: number | undefined,
  ratio: number
): VideoRate[] {
  const factor = ((price ?? pricing.anchor) / pricing.anchor) * ratio
  if (factor === 1) return pricing.rates
  const scale = (rate: string) =>
    String(Number((Number(rate) * factor).toPrecision(10)))
  return pricing.rates.map((row) => ({
    resolution: row.resolution,
    rate: scale(row.rate),
    withVideo: row.withVideo && scale(row.withVideo),
  }))
}

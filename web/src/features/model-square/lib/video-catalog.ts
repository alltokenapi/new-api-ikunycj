import { videoPricing } from '../../pricing/lib/video-pricing'
import type { PricingModel } from '../../pricing/types'
import { getSeedanceDisplayName } from './seedance-model'

const sources = {
  doubao:
    'https://console.volcengine.com/ark/region%3Acn-beijing/docs/model-pricing',
  modelink: 'https://modelink.ai/zh-CN/models',
  kling: 'https://kling.ai/document-api/pricing/base/video',
  magi: 'https://platform.sand.ai/docs/model-pricing/',
}

type PriceUnit =
  | 'CNY / 1M tokens'
  | 'USD / 1M tokens'
  | 'USD / second'
  | 'Units / second'
type PriceBasis =
  | 'No video input'
  | 'No audio or video input'
  | 'With audio'
  | 'Video output'

export type VideoCatalogEntry = {
  vendor?: string
  name: string
  rate: string
  resolution: string
  unit: PriceUnit
  basis: PriceBasis
  source: string
}

const baseCatalog: VideoCatalogEntry[] = [
  ...[
    ['2.6', '720p', '70.00', '11.70'],
    ['2.6-Flash', '480p', '31.00', '5.20'],
    ['2.5', '720p', '70.00', '10.70'],
    ['2.5-Flash', '720p', '46.00', '7.00'],
    ['2.0', '720p', '46.00', '7.00'],
    ['2.0-Fast', '720p', '37.00', '5.60'],
    ['2.0-Mini', '720p', '23.00', '3.50'],
  ].flatMap(
    ([version, resolution, chinaRate, overseasRate]): VideoCatalogEntry[] => [
      {
        name: `Doubao-Seedance-${version}`,
        rate: chinaRate,
        resolution,
        unit: 'CNY / 1M tokens',
        basis: 'No video input',
        source: sources.doubao,
      },
      {
        name: `Dreamina-Seedance-${version}`,
        rate: overseasRate,
        resolution,
        unit: 'USD / 1M tokens',
        basis: 'No video input',
        source: sources.modelink,
      },
    ]
  ),
  {
    name: 'HappyWan',
    rate: '0.043478',
    resolution: '480p',
    unit: 'USD / second',
    basis: 'Video output',
    source: sources.modelink,
  },
  {
    name: 'HappyWan Prime',
    rate: '0.065217',
    resolution: '480p',
    unit: 'USD / second',
    basis: 'Video output',
    source: sources.modelink,
  },
  {
    name: 'Kling 4.5 Preview',
    rate: '0.42',
    resolution: '480p',
    unit: 'Units / second',
    basis: 'No video input',
    source: sources.kling,
  },
  {
    name: 'Kling 4.0',
    rate: '1.0',
    resolution: '720p',
    unit: 'Units / second',
    basis: 'No video input',
    source: sources.kling,
  },
  {
    name: 'Kling 4.0 Flash',
    rate: '0.6',
    resolution: '720p',
    unit: 'Units / second',
    basis: 'No video input',
    source: sources.kling,
  },
  {
    name: 'Kling 3.0 Standard',
    rate: '0.6',
    resolution: '720p',
    unit: 'Units / second',
    basis: 'No audio or video input',
    source: sources.kling,
  },
  {
    name: 'Kling 3.0 Omni',
    rate: '0.6',
    resolution: '720p',
    unit: 'Units / second',
    basis: 'No audio or video input',
    source: sources.kling,
  },
  {
    name: 'Kling 3.0 Turbo',
    rate: '0.8',
    resolution: '720p',
    unit: 'Units / second',
    basis: 'With audio',
    source: sources.kling,
  },

  {
    name: 'Seedance 2.6',
    rate: '70.00',
    resolution: '720p',
    unit: 'CNY / 1M tokens',
    basis: 'No video input',
    source: sources.doubao,
  },
  {
    name: 'Seedance 2.6 Flash',
    rate: '31.00',
    resolution: '480p',
    unit: 'CNY / 1M tokens',
    basis: 'No video input',
    source: sources.doubao,
  },
  {
    name: 'Seedance 2.5',
    rate: '70.00',
    resolution: '720p',
    unit: 'CNY / 1M tokens',
    basis: 'No video input',
    source: sources.doubao,
  },
  {
    name: 'Seedance 2.5 Flash',
    rate: '46.00',
    resolution: '720p',
    unit: 'CNY / 1M tokens',
    basis: 'No video input',
    source: sources.doubao,
  },
  {
    name: 'Seedance 2.0',
    rate: '46.00',
    resolution: '720p',
    unit: 'CNY / 1M tokens',
    basis: 'No video input',
    source: sources.doubao,
  },
  {
    name: 'Seedance 2.0 Fast',
    rate: '37.00',
    resolution: '720p',
    unit: 'CNY / 1M tokens',
    basis: 'No video input',
    source: sources.doubao,
  },
  {
    name: 'Seedance 2.0 Mini',
    rate: '23.00',
    resolution: '720p',
    unit: 'CNY / 1M tokens',
    basis: 'No video input',
    source: sources.doubao,
  },
]

const videoCatalogByName = new Map(
  baseCatalog.map((entry) => [entry.name, entry])
)
for (const pricing of videoPricing.values()) {
  const row =
    pricing.rates.find(
      (rate) => rate.resolution === '720p' && pricing.vendor === 'BytePlus'
    ) ?? pricing.rates[0]
  videoCatalogByName.set(pricing.name, {
    name: pricing.name,
    vendor: pricing.vendor,
    unit: pricing.unit,
    basis: pricing.basis,
    resolution: row.resolution,
    rate: row.rate,
    source: pricing.source,
  })
}
export const videoCatalog = [...videoCatalogByName.values()]

const compact = (name: string) =>
  name.toLowerCase().replaceAll(/[^a-z0-9]/g, '')

const aliases: Record<string, string> = {
  seedance26: 'seedance26',
  seedance26flash: 'seedance26flash',
  seedance25: 'seedance25',
  seedance25flash: 'seedance25flash',
  seedance20: 'seedance20',
  seedance20fast: 'seedance20fast',
  seedance20mini: 'seedance20mini',
  wan30videoprime: 'wan3prime',
  wan3prime: 'wan3prime',
  alibabahappywan: 'happywan',
  alibabahappywanprime: 'happywanprime',
  alibabawan3video: 'wan3',
  wan30: 'wan3',
  wan30video: 'wan3',
  klingv4: 'kling40',
  klingv4flash: 'kling40flash',
  klingvideo40: 'kling40',
  klingvideo40flash: 'kling40flash',
  klingvideo45preview: 'kling45preview',
  klingv3: 'kling30standard',
  klingv30: 'kling30standard',
  kling30: 'kling30standard',
  klingv3omni: 'kling30omni',
  klingv30omni: 'kling30omni',
  klingv3turbo: 'kling30turbo',
  klingv30turbo: 'kling30turbo',
  sandaimagi2: 'magi2',
  sandmagi2: 'magi2',
}

const entriesByName = new Map(
  videoCatalog.map((entry) => [compact(entry.name), entry])
)

export function getVideoCatalogEntry(name: string) {
  const key = compact(
    videoPricing.get(name)?.name ?? getSeedanceDisplayName(name) ?? name
  )
  return entriesByName.get(aliases[key] ?? key)
}

export function matchesVideoCatalogName(name: string, query: string): boolean {
  return compact(name).includes(compact(query))
}

export function toSquareModel(model: PricingModel): PricingModel {
  const entry = getVideoCatalogEntry(model.model_name)
  const displayName = entry?.name ?? getSeedanceDisplayName(model.model_name)
  if (!displayName) return model
  return {
    ...model,
    display_name: displayName,
    vendor_name: model.vendor_name || entry?.vendor,
  }
}

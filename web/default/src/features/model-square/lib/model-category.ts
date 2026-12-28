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
import { ENDPOINT_TYPES } from '@/features/pricing/constants'
import { parseTags } from '@/features/pricing/lib'
import type { PricingModel } from '@/features/pricing/types'

import { getVideoCatalogEntry } from './video-catalog'

export type ModelCategory = 'text' | 'image' | 'video'

export const MODEL_CATEGORIES: ModelCategory[] = ['text', 'image', 'video']

const VIDEO_NAME_PATTERN =
  /sora|veo|kling|pika|video|wan[-3]|hunyuanvideo|seedance|jimeng|hailuo|cogvideo|vidu|luma|runway|t2v|i2v|v2v|magi(?:-|\d|$)/i

const IMAGE_NAME_PATTERN =
  /dall-?e|gpt-image|imagen|flux|midjourney|stable-diffusion|sdxl|seedream|kolors|nano-banana|text-to-image|image-generation/i

export function getModelCategory(
  model: PricingModel,
  overrides?: Record<string, ModelCategory>
): ModelCategory {
  const override = overrides?.[model.model_name ?? '']
  if (override) return override
  if (getVideoCatalogEntry(model.display_name ?? model.model_name))
    return 'video'

  const endpoints = model.supported_endpoint_types ?? []
  if (endpoints.includes(ENDPOINT_TYPES.IMAGE_GENERATION)) return 'image'
  if (endpoints.includes(ENDPOINT_TYPES.OPENAI_VIDEO)) return 'video'

  const tags = new Set(parseTags(model.tags).map((tag) => tag.toLowerCase()))
  if (tags.has('video')) return 'video'
  if (tags.has('image') || tags.has('image-generation')) return 'image'

  const name = model.model_name ?? ''
  if (VIDEO_NAME_PATTERN.test(name)) return 'video'
  if (IMAGE_NAME_PATTERN.test(name)) return 'image'
  return 'text'
}

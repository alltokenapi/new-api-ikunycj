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

export type ModelSquareTab = 'featured' | 'all'

export type BillingMode = 'pay-as-you-go' | 'tiered' | 'per-call'

export type ModelCapability = 'text' | 'image' | 'audio' | 'video'

export interface ModelSquareVendor {
  id: string
  name: string
  icon: string
  count: number
}

export interface ModelSquareEndpoint {
  provider: string
  path: string
  method: string
}

export interface ModelSquarePricingRow {
  groupName: string
  note?: string
  discount?: string
  billingMode: BillingMode
  input?: string
  output?: string
}

export interface ModelSquareDetail {
  longDescription?: string
  endpoints: ModelSquareEndpoint[]
  stableOrder: string[]
  priceOrder: string[]
  pricing: ModelSquarePricingRow[]
}

export interface ModelSquareModel {
  id: string
  name: string
  vendorId: string
  capability: ModelCapability
  description: string
  tags: string[]
  billingMode: BillingMode
  discount?: string
  officialPrice: {
    input?: string
    output?: string
    perCall?: string
  }
  featured?: {
    highlights: string[]
    inputPrice: string
    outputPrice: string
    successRate: string
    p95Latency?: string
  }
  detail?: ModelSquareDetail
}

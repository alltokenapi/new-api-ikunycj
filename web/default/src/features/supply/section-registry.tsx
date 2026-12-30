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
import { createSectionRegistry } from '@/features/system-settings/utils/section-registry'

/**
 * Supplier Center section definitions
 */
const SUPPLY_SECTIONS = [
  {
    id: 'key-review',
    titleKey: 'Key Review',
    build: () => null, // Content is rendered directly in the page component
  },
  {
    id: 'bills',
    titleKey: 'Bills',
    build: () => null, // Content is rendered directly in the page component
  },
  {
    id: 'model-gaps',
    titleKey: 'Model Gaps',
    build: () => null, // Content is rendered directly in the page component
  },
  {
    id: 'suppliers',
    titleKey: 'Suppliers',
    build: () => null, // Content is rendered directly in the page component
  },
  {
    id: 'endpoints',
    titleKey: 'Endpoints (Site Info)',
    build: () => null, // Content is rendered directly in the page component
  },
] as const

export type SupplySectionId = (typeof SUPPLY_SECTIONS)[number]['id']

const supplyRegistry = createSectionRegistry<
  SupplySectionId,
  Record<string, never>,
  []
>({
  sections: SUPPLY_SECTIONS,
  defaultSection: 'key-review',
  basePath: '/supply',
  urlStyle: 'path',
})

export const SUPPLY_SECTION_IDS = supplyRegistry.sectionIds
export const SUPPLY_DEFAULT_SECTION = supplyRegistry.defaultSection

/** Type guard for validating section IDs without casting. */
export function isSupplySectionId(s: string): s is SupplySectionId {
  return (SUPPLY_SECTION_IDS as readonly string[]).includes(s)
}

export const getSupplySectionMeta = supplyRegistry.getSectionMeta

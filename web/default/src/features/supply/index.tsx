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
import { getRouteApi, useNavigate } from '@tanstack/react-router'
import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { SupplyTabPlaceholder } from './components/supply-tab-placeholder'
import {
  SUPPLY_DEFAULT_SECTION,
  SUPPLY_SECTION_IDS,
  type SupplySectionId,
  getSupplySectionMeta,
  isSupplySectionId,
} from './section-registry'

const route = getRouteApi('/_authenticated/supply/$section')

export function SupplyCenter() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const params = route.useParams()
  const activeSection: SupplySectionId =
    params.section && isSupplySectionId(params.section)
      ? params.section
      : SUPPLY_DEFAULT_SECTION
  const meta = getSupplySectionMeta(activeSection)

  const handleSectionChange = useCallback(
    (section: string) => {
      if (!isSupplySectionId(section)) return
      void navigate({
        to: '/supply/$section',
        params: { section },
      })
    },
    [navigate]
  )

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Supplier Center')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='flex h-full min-h-0 flex-col gap-4'>
          <Tabs value={activeSection} onValueChange={handleSectionChange}>
            <TabsList className='max-w-full flex-wrap justify-start group-data-horizontal/tabs:h-auto'>
              {SUPPLY_SECTION_IDS.map((section) => (
                <TabsTrigger key={section} value={section}>
                  {t(getSupplySectionMeta(section).titleKey)}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          <div className='min-h-0 flex-1'>
            <SupplyTabPlaceholder titleKey={meta.titleKey} />
          </div>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

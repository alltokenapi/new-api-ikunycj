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
import { Link } from '@tanstack/react-router'
import { Search, Settings2, Sparkles, Trophy } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Main } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  ModelCard,
  ModelDetailsDrawer,
  PricingSidebar,
} from '@/features/pricing/components'
import { usePricingData } from '@/features/pricing/hooks'
import type { PricingModel, TokenUnit } from '@/features/pricing/types'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { FeaturedConfigDialog } from './components/featured-config-dialog'
import { FeaturedModelCard } from './components/featured-model-card'
import { ModelSquareCompactCard } from './components/model-square-compact-card'
import { VideoCatalogCard } from './components/video-catalog-card'
import {
  useFeaturedModels,
  useModelCategories,
  useModelDiscounts,
} from './lib/featured-store'
import { getModelCategory, type ModelCategory } from './lib/model-category'
import { getSeedanceDisplayName } from './lib/seedance-model'
import { useModelSquareFilters } from './lib/use-model-square-filters'
import {
  getVideoCatalogEntry,
  matchesVideoCatalogName,
  videoCatalog,
} from './lib/video-catalog'

const TOKEN_UNIT: TokenUnit = 'M'

const MODEL_SECTIONS: { id: ModelCategory; label: string }[] = [
  { id: 'text', label: 'Text generation' },
  { id: 'image', label: 'Image generation' },
  { id: 'video', label: 'Video generation' },
]

export function ModelSquare() {
  const { t } = useTranslation()
  const auth = useAuthStore((state) => state.auth)
  const {
    models: pricingModels,
    vendors,
    groupRatio,
    usableGroup,
    endpointMap,
    autoGroups,
    isLoading,
    priceRate,
    usdExchangeRate,
  } = usePricingData()
  const { featuredNames, saveFeaturedNames } = useFeaturedModels()
  const { discounts, saveDiscounts } = useModelDiscounts()
  const { categories, saveCategories } = useModelCategories()
  const [tab, setTab] = useState<'featured' | 'all'>('featured')
  const [selectedModelName, setSelectedModelName] = useState<string | null>(
    null
  )
  const [configOpen, setConfigOpen] = useState(false)

  const isSuperAdmin = auth.user?.role === ROLE.SUPER_ADMIN

  const models = useMemo(() => {
    const catalog = new Map<string, PricingModel>()
    for (const model of pricingModels) {
      const name = model.model_name
      if (
        name.startsWith('bytedance/seedance-') ||
        name.startsWith('byteplus/seedance-')
      ) {
        continue
      }
      const seedanceName = getSeedanceDisplayName(name)
      const displayName =
        getVideoCatalogEntry(seedanceName ?? name)?.name ?? seedanceName
      const key = displayName ?? name
      const current = catalog.get(key)
      if (current && current.model_name.localeCompare(name) <= 0) continue
      catalog.set(
        key,
        displayName
          ? {
              ...model,
              display_name: displayName,
              vendor_name: undefined,
              vendor_icon: undefined,
              vendor_description: undefined,
            }
          : model
      )
    }
    return [...catalog.values()]
  }, [pricingModels])
  const filters = useModelSquareFilters(models)

  const featuredModels = useMemo<PricingModel[]>(() => {
    const modelMap = new Map(
      models.map((model) => [model.display_name ?? model.model_name, model])
    )
    const result = new Set<PricingModel>()
    for (const name of featuredNames) {
      const displayName = getSeedanceDisplayName(name) ?? name
      const model = modelMap.get(
        getVideoCatalogEntry(displayName)?.name ?? displayName
      )
      if (model) result.add(model)
    }
    return result.size > 0 ? [...result] : models.slice(0, 3)
  }, [featuredNames, models])

  const featuredNameSet = useMemo(
    () => new Set(featuredModels.map((model) => model.model_name)),
    [featuredModels]
  )

  const sectionModels = useMemo(() => {
    const groups: Record<ModelCategory, PricingModel[]> = {
      text: [],
      image: [],
      video: [],
    }
    for (const model of models) {
      if (featuredNameSet.has(model.model_name)) continue
      groups[getModelCategory(model, categories)].push(model)
    }
    return groups
  }, [categories, featuredNameSet, models])

  const unavailableVideos = useMemo(() => {
    const available = new Set(
      models.map((model) => model.display_name ?? model.model_name)
    )
    return videoCatalog.filter((entry) => !available.has(entry.name))
  }, [models])
  const matchingUnavailableVideos = !filters.showUnavailableVideos
    ? []
    : unavailableVideos.filter((entry) =>
        matchesVideoCatalogName(entry.name, filters.searchInput)
      )
  const renderVideoCard = (model: PricingModel) => {
    const entry = getVideoCatalogEntry(model.display_name ?? model.model_name)
    return (
      entry && (
        <VideoCatalogCard
          key={model.model_name}
          entry={entry}
          onClick={() => setSelectedModelName(model.model_name)}
        />
      )
    )
  }

  const selectedModel = useMemo(
    () =>
      selectedModelName
        ? (models.find((model) => model.model_name === selectedModelName) ??
          null)
        : null,
    [models, selectedModelName]
  )

  const handleSaveFeatured = useCallback(
    (
      names: string[],
      nextDiscounts: Record<string, string>,
      nextCategories: Record<string, ModelCategory>
    ) => {
      saveFeaturedNames(names)
      saveDiscounts(nextDiscounts)
      saveCategories(nextCategories)
    },
    [saveFeaturedNames, saveDiscounts, saveCategories]
  )

  return (
    <Main>
      <div className='flex flex-wrap items-center justify-between gap-3 px-4 pt-4 pb-3'>
        <div className='bg-muted inline-flex rounded-lg p-1'>
          {(
            [
              { id: 'featured', label: 'Featured Models' },
              { id: 'all', label: 'All Models' },
            ] as const
          ).map((item) => (
            <button
              key={item.id}
              type='button'
              onClick={() => setTab(item.id)}
              className={cn(
                'rounded-md px-3 py-1 text-xs font-medium transition-colors',
                tab === item.id
                  ? 'bg-background text-foreground shadow-sm'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t(item.label)}
            </button>
          ))}
        </div>

        <div className='flex items-center gap-4 text-xs font-medium'>
          {isSuperAdmin && (
            <Button
              size='xs'
              variant='outline'
              onClick={() => setConfigOpen(true)}
              className='gap-1'
            >
              <Settings2 className='size-3.5' />
              {t('Configure Featured Models')}
            </Button>
          )}
          <Link
            to='/rankings'
            className='text-muted-foreground hover:text-foreground inline-flex items-center gap-1.5 transition-colors'
          >
            <Trophy className='size-3.5' />
            {t('Rankings')}
          </Link>
          <Link
            to='/playground'
            className='text-muted-foreground hover:text-foreground inline-flex items-center gap-1.5 transition-colors'
          >
            <Sparkles className='size-3.5' />
            {t('Enter Playground')}
          </Link>
        </div>
      </div>

      <div className='hover-scrollbar min-h-0 flex-1 overflow-auto px-4 pb-6'>
        {isLoading && (
          <p className='text-muted-foreground py-16 text-center text-sm'>
            {t('Loading')}...
          </p>
        )}

        {!isLoading && tab === 'featured' && (
          <div className='mx-auto w-full max-w-[1100px] space-y-6 py-4'>
            {featuredModels.length > 0 && (
              <div className='grid gap-3 md:grid-cols-3'>
                {featuredModels.map(
                  (model) =>
                    renderVideoCard(model) || (
                      <FeaturedModelCard
                        key={model.model_name}
                        model={model}
                        priceRate={priceRate}
                        usdExchangeRate={usdExchangeRate}
                        discountLabel={discounts[model.model_name]}
                        onClick={() => setSelectedModelName(model.model_name)}
                      />
                    )
                )}
              </div>
            )}

            {MODEL_SECTIONS.map((section) => {
              const items = sectionModels[section.id]
              const unavailable =
                section.id === 'video' ? unavailableVideos : []
              if (items.length === 0 && unavailable.length === 0) return null
              return (
                <section key={section.id}>
                  <div className='mb-3 flex items-center gap-2'>
                    <span className='bg-foreground h-3.5 w-0.5 rounded' />
                    <h2 className='text-sm font-bold tracking-tight'>
                      {t(section.label)}
                    </h2>
                    <span className='bg-muted text-muted-foreground inline-flex size-4 items-center justify-center rounded-full text-[10px] font-medium'>
                      {items.length + unavailable.length}
                    </span>
                  </div>
                  <div className='grid gap-2.5 md:grid-cols-2 xl:grid-cols-3'>
                    {items.map(
                      (model) =>
                        renderVideoCard(model) || (
                          <ModelSquareCompactCard
                            key={model.model_name}
                            model={model}
                            discountLabel={discounts[model.model_name]}
                            onClick={() =>
                              setSelectedModelName(model.model_name)
                            }
                          />
                        )
                    )}
                    {unavailable.map((entry) => (
                      <VideoCatalogCard key={entry.name} entry={entry} />
                    ))}
                  </div>
                </section>
              )
            })}
          </div>
        )}

        {!isLoading && tab === 'all' && (
          <div className='grid gap-4 lg:grid-cols-[280px_minmax(0,1fr)] xl:grid-cols-[330px_minmax(0,1fr)]'>
            <PricingSidebar
              quotaTypeFilter={filters.quotaTypeFilter}
              endpointTypeFilter={filters.endpointTypeFilter}
              vendorFilter={filters.vendorFilter}
              tagFilter={filters.tagFilter}
              onQuotaTypeChange={filters.setQuotaTypeFilter}
              onEndpointTypeChange={filters.setEndpointTypeFilter}
              onVendorChange={filters.setVendorFilter}
              onTagChange={filters.setTagFilter}
              vendors={vendors}
              tags={filters.availableTags}
              models={models}
              hasActiveFilters={
                filters.hasActiveFilters || filters.hasPendingChanges
              }
              onClearFilters={filters.clearFilters}
              onApply={filters.applyFilters}
              applyDisabled={!filters.hasPendingChanges}
              className='hover-scrollbar sticky top-0 hidden max-h-[calc(100dvh-9rem)] self-start overflow-y-auto lg:block'
            />

            <div className='min-w-0'>
              <div className='mb-3 flex flex-wrap items-center gap-3'>
                <h2 className='text-base font-bold tracking-tight'>
                  {t('Models {{count}}', {
                    count:
                      filters.filteredModels.length +
                      matchingUnavailableVideos.length,
                  })}
                </h2>
                <div className='relative w-full max-w-xs'>
                  <Search className='text-muted-foreground/60 pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2' />
                  <Input
                    value={filters.searchInput}
                    onChange={(e) => filters.setSearchInput(e.target.value)}
                    placeholder={t('Search model name')}
                    className='pl-8'
                  />
                </div>
              </div>

              <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4'>
                {filters.filteredModels.map(
                  (model) =>
                    renderVideoCard(model) || (
                      <ModelCard
                        key={model.model_name}
                        model={model}
                        tokenUnit={TOKEN_UNIT}
                        priceRate={priceRate}
                        usdExchangeRate={usdExchangeRate}
                        showOfficialPrice
                        discountLabel={discounts[model.model_name]}
                        onClick={() => setSelectedModelName(model.model_name)}
                      />
                    )
                )}
                {matchingUnavailableVideos.map((entry) => (
                  <VideoCatalogCard key={entry.name} entry={entry} />
                ))}
              </div>

              {filters.filteredModels.length +
                matchingUnavailableVideos.length ===
                0 && (
                <p className='text-muted-foreground py-16 text-center text-sm'>
                  {t('No models found')}
                </p>
              )}
            </div>
          </div>
        )}
      </div>

      {selectedModel && (
        <ModelDetailsDrawer
          open={Boolean(selectedModel)}
          onOpenChange={(open) => {
            if (!open) setSelectedModelName(null)
          }}
          model={selectedModel}
          groupRatio={groupRatio}
          usableGroup={usableGroup}
          endpointMap={
            endpointMap as Record<string, { path?: string; method?: string }>
          }
          autoGroups={autoGroups}
          priceRate={priceRate}
          usdExchangeRate={usdExchangeRate}
          tokenUnit={TOKEN_UNIT}
          showRechargePrice={false}
        />
      )}

      {isSuperAdmin && (
        <FeaturedConfigDialog
          open={configOpen}
          onOpenChange={setConfigOpen}
          models={models}
          selectedNames={featuredNames}
          discounts={discounts}
          categories={categories}
          onSave={handleSaveFeatured}
        />
      )}
    </Main>
  )
}

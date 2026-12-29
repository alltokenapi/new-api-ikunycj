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
import { useCallback, useState } from 'react'

import { type ModelCategory, MODEL_CATEGORIES } from './model-category'

const STORAGE_KEY = 'model-square-featured-models-v1'
const DISCOUNTS_STORAGE_KEY = 'model-square-model-discounts-v1'
const CATEGORIES_STORAGE_KEY = 'model-square-model-categories-v1'

const DEFAULT_FEATURED_NAMES = [
  'gpt-6.3-astra',
  'claude-fable-5-2',
  'gemini-4-neon',
]

function loadFeaturedNames(): string[] {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return DEFAULT_FEATURED_NAMES
    const parsed = JSON.parse(raw) as unknown
    if (Array.isArray(parsed)) {
      return parsed.filter((item): item is string => typeof item === 'string')
    }
  } catch {
    // fall back to default names
  }
  return DEFAULT_FEATURED_NAMES
}

export function useFeaturedModels() {
  const [featuredNames, setFeaturedNames] =
    useState<string[]>(loadFeaturedNames)

  const saveFeaturedNames = useCallback((names: string[]) => {
    setFeaturedNames(names)
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(names))
    } catch {
      // ignore storage quota errors
    }
  }, [])

  return { featuredNames, saveFeaturedNames }
}

function loadDiscounts(): Record<string, string> {
  try {
    const raw = window.localStorage.getItem(DISCOUNTS_STORAGE_KEY)
    if (!raw) return {}
    const parsed = JSON.parse(raw) as unknown
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      const result: Record<string, string> = {}
      for (const [key, value] of Object.entries(parsed)) {
        if (typeof value === 'string' && value.trim()) {
          result[key] = value.trim()
        }
      }
      return result
    }
  } catch {
    // fall back to empty discounts
  }
  return {}
}

export function useModelDiscounts() {
  const [discounts, setDiscounts] =
    useState<Record<string, string>>(loadDiscounts)

  const saveDiscounts = useCallback((next: Record<string, string>) => {
    const cleaned: Record<string, string> = {}
    for (const [key, value] of Object.entries(next)) {
      const trimmed = value.trim()
      if (trimmed) cleaned[key] = trimmed
    }
    setDiscounts(cleaned)
    try {
      window.localStorage.setItem(
        DISCOUNTS_STORAGE_KEY,
        JSON.stringify(cleaned)
      )
    } catch {
      // ignore storage quota errors
    }
  }, [])

  return { discounts, saveDiscounts }
}

function loadCategories(): Record<string, ModelCategory> {
  try {
    const raw = window.localStorage.getItem(CATEGORIES_STORAGE_KEY)
    if (!raw) return {}
    const parsed = JSON.parse(raw) as unknown
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      const result: Record<string, ModelCategory> = {}
      for (const [key, value] of Object.entries(parsed)) {
        if (MODEL_CATEGORIES.includes(value as ModelCategory)) {
          result[key] = value as ModelCategory
        }
      }
      return result
    }
  } catch {
    // fall back to empty categories
  }
  return {}
}

export function useModelCategories() {
  const [categories, setCategories] =
    useState<Record<string, ModelCategory>>(loadCategories)

  const saveCategories = useCallback(
    (next: Record<string, ModelCategory>) => {
      const cleaned: Record<string, ModelCategory> = {}
      for (const [key, value] of Object.entries(next)) {
        if (MODEL_CATEGORIES.includes(value)) cleaned[key] = value
      }
      setCategories(cleaned)
      try {
        window.localStorage.setItem(
          CATEGORIES_STORAGE_KEY,
          JSON.stringify(cleaned)
        )
      } catch {
        // ignore storage quota errors
      }
    },
    []
  )

  return { categories, saveCategories }
}

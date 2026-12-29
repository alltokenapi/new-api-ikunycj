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

import type { ModelSquareModel } from '../types'
import { MOCK_MODELS } from './mock-data'

const STORAGE_KEY = 'model-square-models-v1'

function loadModels(): ModelSquareModel[] {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return MOCK_MODELS
    const parsed = JSON.parse(raw) as unknown
    if (Array.isArray(parsed) && parsed.length > 0) {
      return parsed as ModelSquareModel[]
    }
  } catch {
    // fall back to built-in mock data
  }
  return MOCK_MODELS
}

export function useModelSquareModels() {
  const [models, setModels] = useState<ModelSquareModel[]>(loadModels)

  const persist = useCallback((next: ModelSquareModel[]) => {
    setModels(next)
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
    } catch {
      // ignore storage quota errors
    }
  }, [])

  const saveModel = useCallback(
    (model: ModelSquareModel) => {
      setModels((current) => {
        const exists = current.some((item) => item.id === model.id)
        const next = exists
          ? current.map((item) => (item.id === model.id ? model : item))
          : [model, ...current]
        try {
          window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
        } catch {
          // ignore storage quota errors
        }
        return next
      })
    },
    []
  )

  const deleteModel = useCallback((id: string) => {
    setModels((current) => {
      const next = current.filter((item) => item.id !== id)
      try {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
      } catch {
        // ignore storage quota errors
      }
      return next
    })
  }, [])

  const resetModels = useCallback(() => {
    persist(MOCK_MODELS)
  }, [persist])

  return { models, saveModel, deleteModel, resetModels }
}

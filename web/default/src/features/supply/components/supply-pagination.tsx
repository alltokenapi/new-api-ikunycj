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
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

type SupplyPaginationProps = {
  page: number
  total: number
  pageSize: number
  onPageChange: (page: number) => void
}

export function SupplyPagination(props: SupplyPaginationProps) {
  const { t } = useTranslation()
  const totalPages = Math.max(
    1,
    Math.ceil(props.total / Math.max(1, props.pageSize))
  )

  return (
    <div className='flex flex-wrap items-center justify-between gap-2 text-sm'>
      <div className='text-muted-foreground'>
        {t('Total:')} {props.total}
      </div>
      <div className='flex items-center gap-2'>
        <span className='text-muted-foreground'>
          {t('Page {{current}} of {{total}}', {
            current: props.page,
            total: totalPages,
          })}
        </span>
        <Button
          variant='outline'
          size='icon'
          className='h-8 w-8'
          disabled={props.page <= 1}
          onClick={() => props.onPageChange(props.page - 1)}
          aria-label={t('Previous page')}
        >
          <ChevronLeft className='h-4 w-4' />
        </Button>
        <Button
          variant='outline'
          size='icon'
          className='h-8 w-8'
          disabled={props.page >= totalPages}
          onClick={() => props.onPageChange(props.page + 1)}
          aria-label={t('Next page')}
        >
          <ChevronRight className='h-4 w-4' />
        </Button>
      </div>
    </div>
  )
}

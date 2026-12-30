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
import { Inbox } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'

type SupplyTabPlaceholderProps = {
  titleKey: string
}

export function SupplyTabPlaceholder({ titleKey }: SupplyTabPlaceholderProps) {
  const { t } = useTranslation()

  return (
    <div className='rounded-lg border p-6'>
      <Empty className='border-none p-0'>
        <EmptyHeader>
          <EmptyMedia variant='icon'>
            <Inbox className='size-6' />
          </EmptyMedia>
          <EmptyTitle>{t(titleKey)}</EmptyTitle>
          <EmptyDescription>{t('Coming soon')}</EmptyDescription>
        </EmptyHeader>
      </Empty>
    </div>
  )
}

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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { GlobalSettingsCard } from '../global-settings-card'

test('admins can restrict links to public model IDs or clear the list', async () => {
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const client = new QueryClient()
  const actions = document.createElement('div')
  document.body.append(actions)
  try {
    render(
      <QueryClientProvider client={client}>
        <SettingsPageProvider actionsContainer={actions}>
          <GlobalSettingsCard
            defaultValues={{
              global: {
                pass_through_request_enabled: false,
                video_direct_url_models: 'dreamina-seedance-*',
                thinking_model_blacklist: '[]',
                chat_completions_to_responses_policy: '{}',
              },
              general_setting: {
                ping_interval_enabled: false,
                ping_interval_seconds: 60,
              },
            }}
          />
        </SettingsPageProvider>
      </QueryClientProvider>
    )
    const input = screen.getByRole('textbox', {
      name: 'Models with direct video links',
    })
    const save = screen.getByRole('button', { name: 'Save Changes' })
    expect(input).toHaveValue('dreamina-seedance-*')
    fireEvent.change(input, { target: { value: '*' } })
    fireEvent.click(save)
    expect(await screen.findByText('Invalid parameters')).toBeVisible()
    expect(put).not.toHaveBeenCalled()
    for (const value of ['dreamina-seedance-*, wan3.0', '']) {
      fireEvent.change(input, { target: { value } })
      fireEvent.click(save)
      await waitFor(() =>
        expect(put).toHaveBeenLastCalledWith('/api/option/', {
          key: 'global.video_direct_url_models',
          value: value.replace(' ', ''),
        })
      )
    }
  } finally {
    put.mockRestore()
    actions.remove()
    client.clear()
  }
})

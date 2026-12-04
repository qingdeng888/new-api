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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeEach, expect, test, vi } from 'vitest'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { CheckinSettingsSection } from '../../general/checkin-settings-section'

const updateSystemOption = vi.fn()

vi.mock('../../api', () => ({
  updateSystemOption: (...args: unknown[]) => updateSystemOption(...args),
  updatePasskeyDomains: vi.fn(),
}))

const defaults = {
  enabled: true,
  minQuota: 1000,
  maxQuota: 10000,
  dailyQuotaLimit: 0,
  resetHour: 8,
}

function Fixture() {
  const [actions, setActions] = useState<HTMLDivElement | null>(null)
  return (
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { mutations: { retry: false } } })
      }
    >
      <SettingsPageProvider actionsContainer={actions}>
        <div ref={setActions} />
        <CheckinSettingsSection defaultValues={defaults} />
      </SettingsPageProvider>
    </QueryClientProvider>
  )
}

beforeEach(() => {
  updateSystemOption.mockReset()
  updateSystemOption.mockResolvedValue({ success: true, data: {} })
})

// The reset hour is what makes check-in rewards and channel token limits roll
// over at the operator's hour, so the form must submit it under its own option.
test('saves the usage window reset hour', async () => {
  const user = userEvent.setup()
  render(<Fixture />)

  const hourInput = await screen.findByLabelText('Usage window reset hour')
  await user.clear(hourInput)
  await user.type(hourInput, '6')
  await user.click(
    await screen.findByRole('button', { name: 'Save check-in settings' })
  )

  await waitFor(() => expect(updateSystemOption).toHaveBeenCalled())
  const payloads = updateSystemOption.mock.calls.map(
    (call) => call[0] as { key: string; value: string }
  )
  expect(payloads).toContainEqual({
    key: 'usage_window_setting.reset_hour',
    value: '6',
  })
})

// The input must not accept an hour that cannot open a window.
test('rejects an hour outside 0-23', async () => {
  const user = userEvent.setup()
  render(<Fixture />)

  const hourInput = await screen.findByLabelText('Usage window reset hour')
  await user.clear(hourInput)
  await user.type(hourInput, '24')
  await user.click(
    await screen.findByRole('button', { name: 'Save check-in settings' })
  )

  await waitFor(() =>
    expect(updateSystemOption).not.toHaveBeenCalledWith(
      expect.objectContaining({ key: 'usage_window_setting.reset_hour' })
    )
  )
})

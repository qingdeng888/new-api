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
import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { CheckinCalendarCard } from '../components/checkin-calendar-card'
import type { CheckinStatusResponse } from '../types'

const getCheckinStatus = vi.fn<() => Promise<unknown>>()
const performCheckin = vi.fn<() => Promise<unknown>>()

vi.mock('../api', () => ({
  getCheckinStatus: () => getCheckinStatus(),
  performCheckin: () => performCheckin(),
}))

function statusResponse(
  overrides: Partial<CheckinStatusResponse> = {}
): { success: boolean; data: CheckinStatusResponse } {
  return {
    success: true,
    data: {
      enabled: true,
      stats: {
        checked_in_today: false,
        total_checkins: 0,
        total_quota: 0,
        checkin_count: 0,
        records: [],
      },
      ...overrides,
    },
  }
}

function renderCard() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <CheckinCalendarCard
        checkinEnabled
        turnstileEnabled={false}
        turnstileSiteKey=''
      />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  getCheckinStatus.mockReset()
  performCheckin.mockReset()
})

describe('check-in card daily allowance', () => {
  it('disables check-in and names the reset time when the day is used up', async () => {
    getCheckinStatus.mockResolvedValue(
      statusResponse({ daily_quota_limit: 1000, daily_quota_used: 1000, daily_exhausted: true })
    )

    renderCard()

    const button = await screen.findByRole('button', { name: 'Rewards claimed' })
    expect(button).toBeDisabled()
    expect(
      screen.getByText(
        "Today's rewards have all been claimed. Please come back tomorrow at 08:00"
      )
    ).toBeInTheDocument()
    expect(performCheckin).not.toHaveBeenCalled()
  })

  it('leaves check-in available while the day still has room', async () => {
    getCheckinStatus.mockResolvedValue(
      statusResponse({ daily_quota_limit: 1000, daily_quota_used: 400, daily_exhausted: false })
    )

    renderCard()

    const button = await screen.findByRole('button', { name: 'Check in now' })
    expect(button).not.toBeDisabled()
    expect(
      screen.queryByText(
        "Today's rewards have all been claimed. Please come back tomorrow at 08:00"
      )
    ).not.toBeInTheDocument()
  })

  it('keeps check-in available when no daily cap is configured', async () => {
    getCheckinStatus.mockResolvedValue(statusResponse({ daily_quota_limit: 0 }))

    renderCard()

    const button = await screen.findByRole('button', { name: 'Check in now' })
    expect(button).not.toBeDisabled()
  })

  it('reports the quota already awarded today against the cap', async () => {
    getCheckinStatus.mockResolvedValue(
      statusResponse({ daily_quota_limit: 1000, daily_quota_used: 400, daily_exhausted: false })
    )

    renderCard()

    expect(await screen.findByText('Claimed today')).toBeInTheDocument()
    // The interpolated cap renders as its value, not as the raw key.
    expect(screen.getByText(/^of /)).toBeInTheDocument()
  })

  it('marks the day as used up once the total is claimed', async () => {
    getCheckinStatus.mockResolvedValue(
      statusResponse({ daily_quota_limit: 1000, daily_quota_used: 1000, daily_exhausted: true })
    )

    renderCard()

    expect(
      await screen.findByText('Claimed today (used up)')
    ).toBeInTheDocument()
  })

  // Without a configured cap there is no total to report, so the card keeps
  // its original three cells.
  it('hides the daily total when the operator set no cap', async () => {
    getCheckinStatus.mockResolvedValue(statusResponse({ daily_quota_limit: 0 }))

    renderCard()

    await screen.findByRole('button', { name: 'Check in now' })
    expect(screen.queryByText('Claimed today')).not.toBeInTheDocument()
  })
})

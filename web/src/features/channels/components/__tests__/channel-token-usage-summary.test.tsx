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
import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import type { Channel } from '../../types'
import { ChannelTokenUsageSummary } from '../channel-token-usage-summary'

function channel(overrides: Partial<Channel>): Channel {
  return {
    id: 1,
    name: 'Channel',
    type: 1,
    status: 1,
    group: 'default',
    models: 'gpt-4o',
    ...overrides,
  } as Channel
}

// A window with no limit is unrestricted, so only the windows the operator
// capped are shown. A channel limited per day alone gets a single figure.
test('shows only the windows that carry a limit', () => {
  render(
    <ChannelTokenUsageSummary
      channel={channel({
        token_limit_day: 1000,
        token_used_day: 600,
        token_limit_week: 0,
        token_used_week: 0,
        token_limit_month: 0,
        token_used_month: 0,
      })}
    />
  )

  expect(screen.getByText('Token usage')).toBeInTheDocument()
  expect(screen.getByText('Today')).toBeInTheDocument()
  expect(screen.getByText('600')).toBeInTheDocument()
  expect(screen.getByText('1,000')).toBeInTheDocument()

  expect(screen.queryByText('This week')).not.toBeInTheDocument()
  expect(screen.queryByText('This month')).not.toBeInTheDocument()
})

test('shows every window the operator capped', () => {
  render(
    <ChannelTokenUsageSummary
      channel={channel({
        token_limit_day: 1000,
        token_used_day: 600,
        token_limit_week: 5000,
        token_used_week: 1200,
        token_limit_month: 20000,
        token_used_month: 3000,
      })}
    />
  )

  expect(screen.getByText('Today')).toBeInTheDocument()
  expect(screen.getByText('This week')).toBeInTheDocument()
  expect(screen.getByText('This month')).toBeInTheDocument()
  expect(screen.getByText('5,000')).toBeInTheDocument()
  expect(screen.getByText('20,000')).toBeInTheDocument()
})

// An unlimited channel has no capacity to report at all.
test('renders nothing when no window is capped', () => {
  const { container } = render(
    <ChannelTokenUsageSummary channel={channel({})} />
  )

  expect(container).toBeEmptyDOMElement()
})

// Reaching the cap has to be visible, because the channel stops serving the
// models it holds until the window resets.
test('marks a window once it is used up', () => {
  render(
    <ChannelTokenUsageSummary
      channel={channel({ token_limit_day: 1000, token_used_day: 1000 })}
    />
  )

  const day = screen.getByText('Today').closest('[data-exhausted]')
  expect(day).not.toBeNull()
  expect(day).toHaveTextContent('1,000 / 1,000')
})

test('formats the figures for the interface language', () => {
  render(
    <ChannelTokenUsageSummary
      channel={channel({ token_limit_day: 1234567, token_used_day: 500 })}
    />
  )

  // The default interface language groups thousands with a comma.
  expect(screen.getByText('1,234,567')).toBeInTheDocument()
})

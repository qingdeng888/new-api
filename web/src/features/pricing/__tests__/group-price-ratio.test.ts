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
import { describe, expect, test } from 'vitest'

import {
  formatGroupPriceRatios,
  multiplierForComponent,
  parseGroupPriceRatios,
} from '@/lib/group-price-ratio'

import {
  componentForBillingKey,
  formatDynamicUnitPrice,
} from '../lib/dynamic-price'

const translate = (key: string) => key

describe('multiplierForComponent', () => {
  test('uses the component value when the group refines it', () => {
    expect(multiplierForComponent({ completion: 3 }, 'completion', 2)).toBe(3)
  })

  // A group that only refines some components must keep billing the rest at its
  // total ratio rather than dropping them to zero.
  test('falls back to the total ratio for an unrefined component', () => {
    expect(multiplierForComponent({ completion: 3 }, 'input', 2)).toBe(2)
    expect(multiplierForComponent(undefined, 'input', 2)).toBe(2)
  })

  test('keeps an explicit zero, which means that component is free', () => {
    expect(multiplierForComponent({ cache_read: 0 }, 'cache_read', 2)).toBe(0)
  })

  test('ignores a value that could not price anything', () => {
    expect(multiplierForComponent({ input: Number.NaN }, 'input', 2)).toBe(2)
    expect(multiplierForComponent({ input: -1 }, 'input', 2)).toBe(2)
  })
})

describe('componentForBillingKey', () => {
  test('routes each billing variable to the component it prices', () => {
    expect(componentForBillingKey('p', 'input')).toBe('input')
    expect(componentForBillingKey('c', 'output')).toBe('completion')
    expect(componentForBillingKey('cr', 'input')).toBe('cache_read')
    expect(componentForBillingKey('cc', 'input')).toBe('cache_write')
    expect(componentForBillingKey('cc1h', 'input')).toBe('cache_write')
    expect(componentForBillingKey('cc12h', 'input')).toBe('cache_write')
  })
})

describe('formatDynamicUnitPrice', () => {
  const options = {
    tokenUnit: 'M' as const,
    groupRatioMultiplier: 2,
    componentRatios: { completion: 3, input: 1 },
    priceRate: 1,
    usdExchangeRate: 1,
  }

  test('applies the requested component multiplier', () => {
    const input = formatDynamicUnitPrice(1_000_000, options, 'input')
    const completion = formatDynamicUnitPrice(1_000_000, options, 'completion')
    // input uses 1, completion uses 3, out of the same base price.
    expect(input).not.toBe(completion)
  })

  test('keeps the total multiplier when the component is not refined', () => {
    const cacheRead = formatDynamicUnitPrice(1_000_000, options, 'cache_read')
    const totalOnly = formatDynamicUnitPrice(
      1_000_000,
      { tokenUnit: 'M' as const, groupRatioMultiplier: 2 },
      'cache_read'
    )
    expect(cacheRead).toBe(totalOnly)
  })
})

describe('formatGroupPriceRatios', () => {
  test('lists the refined components in a fixed order', () => {
    expect(
      formatGroupPriceRatios(
        { completion: 3, input: 1, cache_read: 0.5 },
        translate
      )
    ).toBe('Input 1 · Completion 3 · Cache read 0.5')
  })

  test('renders nothing when no component is refined', () => {
    expect(formatGroupPriceRatios(undefined, translate)).toBe('')
    expect(formatGroupPriceRatios({}, translate)).toBe('')
  })
})

describe('parseGroupPriceRatios', () => {
  test('keeps finite non-negative components and drops the rest', () => {
    expect(
      parseGroupPriceRatios({ input: 1, completion: -1, cache_read: 'x' })
    ).toEqual({ input: 1 })
  })

  test('returns undefined when nothing usable is left', () => {
    expect(parseGroupPriceRatios({})).toBeUndefined()
    expect(parseGroupPriceRatios(null)).toBeUndefined()
    expect(parseGroupPriceRatios({ input: -2 })).toBeUndefined()
  })
})

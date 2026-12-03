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
import { formatPrice, formatRequestPrice } from '../lib/price'
import type { PricingModel } from '../types'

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

// The model square's ordinary ratio models price through formatPrice, which is
// a different path from the dynamic one and used to apply the total multiplier
// to every component.
describe('formatPrice applies the component multiplier', () => {
  const baseModel = {
    model_name: 'gpt-4o',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 2,
    cache_ratio: 0.5,
    enable_groups: ['vip'],
    group_ratio: { vip: 2 },
    group_price_ratio: {
      vip: { input: 1, completion: 3, cache_read: 0.5 },
    },
  } as unknown as PricingModel

  // Same model with one flat multiplier, used to express the expected price.
  const flat = (ratio: number) =>
    ({
      ...baseModel,
      group_ratio: { vip: ratio },
      group_price_ratio: undefined,
    }) as unknown as PricingModel

  test('input uses its own multiplier rather than the total', () => {
    expect(formatPrice(baseModel, 'input', 'M', false, 1, 1, 'vip')).toBe(
      formatPrice(flat(1), 'input', 'M', false, 1, 1, 'vip')
    )
  })

  test('completion uses its own multiplier', () => {
    expect(formatPrice(baseModel, 'output', 'M', false, 1, 1, 'vip')).toBe(
      formatPrice(flat(3), 'output', 'M', false, 1, 1, 'vip')
    )
  })

  test('cache read uses its own multiplier', () => {
    expect(formatPrice(baseModel, 'cache', 'M', false, 1, 1, 'vip')).toBe(
      formatPrice(flat(0.5), 'cache', 'M', false, 1, 1, 'vip')
    )
  })

  // Without a selected group the square shows the best price available, which
  // is now the minimum of each component rather than the minimum total.
  test('uses the cheapest component across the groups when none is selected', () => {
    expect(formatPrice(baseModel, 'input', 'M', false, 1, 1, undefined)).toBe(
      formatPrice(flat(1), 'input', 'M', false, 1, 1, undefined)
    )
    expect(formatPrice(baseModel, 'cache', 'M', false, 1, 1, undefined)).toBe(
      formatPrice(flat(0.5), 'cache', 'M', false, 1, 1, undefined)
    )
  })

  // A group that does not refine a component competes with its total ratio, so
  // a refined group cannot make that component look cheaper than it is.
  test('lets an unrefined group compete with its total ratio', () => {
    const twoGroups = {
      ...baseModel,
      enable_groups: ['vip', 'basic'],
      group_ratio: { vip: 2, basic: 0.4 },
      group_price_ratio: { vip: { input: 1 } },
    } as unknown as PricingModel

    // input: min(1 from vip, 0.4 from basic) = 0.4
    expect(formatPrice(twoGroups, 'input', 'M', false, 1, 1, undefined)).toBe(
      formatPrice(flat(0.4), 'input', 'M', false, 1, 1, undefined)
    )
    // completion is not refined by vip, so it compares 2 against 0.4.
    expect(formatPrice(twoGroups, 'output', 'M', false, 1, 1, undefined)).toBe(
      formatPrice(flat(0.4), 'output', 'M', false, 1, 1, undefined)
    )
  })
})

describe('formatRequestPrice uses the per-call multiplier', () => {
  const requestModel = {
    model_name: 'fixed-model',
    quota_type: 1,
    model_price: 0.02,
    enable_groups: ['vip'],
    group_ratio: { vip: 2 },
    group_price_ratio: { vip: { per_call: 5 } },
  } as unknown as PricingModel

  test('applies the per-call multiplier', () => {
    const flat = {
      ...requestModel,
      group_ratio: { vip: 5 },
      group_price_ratio: undefined,
    } as unknown as PricingModel
    expect(formatRequestPrice(requestModel, false, 1, 1, 'vip')).toBe(
      formatRequestPrice(flat, false, 1, 1, 'vip')
    )
  })
})

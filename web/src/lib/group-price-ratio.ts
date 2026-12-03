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

/**
 * The price components a group multiplier can be refined into, matching the
 * identifiers the backend stores in group_price_ratio.
 */
export const GROUP_PRICE_RATIO_KEYS = [
  'input',
  'completion',
  'cache_read',
  'cache_write',
  'per_call',
] as const

export type GroupPriceRatioKey = (typeof GROUP_PRICE_RATIO_KEYS)[number]

/** Short labels used where a component name sits beside a price. */
export const GROUP_PRICE_RATIO_LABELS: Record<GroupPriceRatioKey, string> = {
  input: 'Input',
  completion: 'Completion',
  cache_read: 'Cache read',
  cache_write: 'Cache write',
  per_call: 'Per-call',
}

/** Component multipliers keyed by component name, explicit entries only. */
export type GroupPriceRatios = Partial<Record<GroupPriceRatioKey, number>>

/**
 * multiplierForComponent returns the multiplier a group applies to one price
 * component. A component the group does not refine uses the group's total
 * ratio, so a caller never has to branch on whether refinement is configured.
 */
export function multiplierForComponent(
  ratios: GroupPriceRatios | undefined,
  component: GroupPriceRatioKey,
  totalRatio: number
): number {
  const explicit = ratios?.[component]
  if (
    typeof explicit === 'number' &&
    Number.isFinite(explicit) &&
    explicit >= 0
  ) {
    return explicit
  }
  return totalRatio
}

/**
 * formatGroupPriceRatios renders the refined multipliers as a compact,
 * translatable string, in the fixed order above so the same group always reads
 * the same way. Returns an empty string when nothing is refined.
 */
export function formatGroupPriceRatios(
  ratios: GroupPriceRatios | undefined,
  translate: (key: string) => string
): string {
  if (!ratios) return ''
  return GROUP_PRICE_RATIO_KEYS.flatMap((component) => {
    const value = ratios[component]
    if (typeof value !== 'number' || !Number.isFinite(value)) return []
    return [`${translate(GROUP_PRICE_RATIO_LABELS[component])} ${value}`]
  }).join(' · ')
}

/** Reads the refined multipliers out of a server-provided object. */
export function parseGroupPriceRatios(
  value: unknown
): GroupPriceRatios | undefined {
  if (!value || typeof value !== 'object') return undefined
  const parsed: GroupPriceRatios = {}
  for (const component of GROUP_PRICE_RATIO_KEYS) {
    const ratio = (value as Record<string, unknown>)[component]
    if (typeof ratio === 'number' && Number.isFinite(ratio) && ratio >= 0) {
      parsed[component] = ratio
    }
  }
  return Object.keys(parsed).length > 0 ? parsed : undefined
}

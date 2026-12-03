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
 * The price components a group multiplier can be refined into. The identifiers
 * are the ones the backend stores in group_price_ratio, so they must not be
 * renamed without migrating the stored document.
 */
export const GROUP_PRICE_COMPONENTS = [
  {
    value: 'input',
    label: 'Input price ratio',
    description: 'Multiplier applied to the prompt price',
  },
  {
    value: 'completion',
    label: 'Completion price ratio',
    description: 'Multiplier applied to the completion price',
  },
  {
    value: 'cache_read',
    label: 'Cache read ratio',
    description: 'Multiplier applied to cached prompt reads',
  },
  {
    value: 'cache_write',
    label: 'Cache write ratio',
    description: 'Multiplier applied to cache writes',
  },
  {
    value: 'per_call',
    label: 'Per-call price ratio',
    description: 'Multiplier applied to a fixed price per request',
  },
] as const

export type GroupPriceComponent =
  (typeof GROUP_PRICE_COMPONENTS)[number]['value']

/** Component multipliers keyed by component name, explicit entries only. */
export type GroupPriceRatios = Partial<Record<GroupPriceComponent, number>>

/**
 * groupPriceRatiosToJSON renders the document the option endpoint stores,
 * omitting a group that has no explicit component so the backend keeps falling
 * back to that group's total ratio.
 */
export function groupPriceRatiosToJSON(
  entries: Array<{ name: string; ratios: GroupPriceRatios }>
): string {
  const document: Record<string, Record<string, number>> = {}
  for (const entry of entries) {
    const name = entry.name.trim()
    if (!name) continue
    const resolved: Record<string, number> = {}
    for (const component of GROUP_PRICE_COMPONENTS) {
      const value = entry.ratios[component.value]
      if (value === undefined || !Number.isFinite(value) || value < 0) continue
      resolved[component.value] = value
    }
    if (Object.keys(resolved).length > 0) {
      document[name] = resolved
    }
  }
  return JSON.stringify(document, null, 2)
}

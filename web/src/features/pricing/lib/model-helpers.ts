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
import {
  GROUP_PRICE_RATIO_KEYS,
  parseGroupPriceRatios,
  type GroupPriceRatios,
} from '@/lib/group-price-ratio'

import { EXCLUDED_GROUPS, FILTER_ALL, QUOTA_TYPE_VALUES } from '../constants'
import type { PricingModel } from '../types'

// ----------------------------------------------------------------------------
// Model Helper Utilities
// ----------------------------------------------------------------------------

/**
 * Get available groups for a model
 */
export function getAvailableGroups(
  model: PricingModel,
  usableGroup: Record<string, { desc: string; ratio: number }>
): string[] {
  const modelEnableGroups = Array.isArray(model.enable_groups)
    ? model.enable_groups
    : []

  return Object.keys(usableGroup)
    .filter((g) => !EXCLUDED_GROUPS.includes(g))
    .filter((g) => modelEnableGroups.includes(g))
}

/**
 * Read a configured group ratio while preserving valid zero ratios.
 */
export function getConfiguredGroupRatio(
  groupRatio: Record<string, number>,
  group: string
): number {
  const ratio = groupRatio[group]
  return typeof ratio === 'number' && Number.isFinite(ratio) ? ratio : 1
}

/**
 * Resolve the refined multipliers of the group whose price the square is
 * showing. Without a specific group selected the square compares across groups,
 * where a per-component refinement has no single meaning, so it returns
 * undefined and the display keeps using the total ratio.
 */
export function getDisplayComponentRatios(
  model: PricingModel,
  selectedGroup?: string
): GroupPriceRatios | undefined {
  if (selectedGroup && selectedGroup !== FILTER_ALL) {
    return parseGroupPriceRatios(model.group_price_ratio?.[selectedGroup])
  }

  // Without a specific group the square shows the best price available to the
  // viewer, which is the minimum of each component across the model's groups. A
  // group that does not refine a component contributes its total ratio, so a
  // refined group cannot hide behind an unrefined one.
  const groups = Array.isArray(model.enable_groups) ? model.enable_groups : []
  if (groups.length === 0) return undefined

  const groupRatio = model.group_ratio || {}
  const refined: GroupPriceRatios = {}
  for (const component of GROUP_PRICE_RATIO_KEYS) {
    let min = Number.POSITIVE_INFINITY
    for (const group of groups) {
      const explicit = model.group_price_ratio?.[group]?.[component]
      const value =
        typeof explicit === 'number' && Number.isFinite(explicit)
          ? explicit
          : getConfiguredGroupRatio(groupRatio, group)
      if (value < min) min = value
    }
    if (Number.isFinite(min)) refined[component] = min
  }
  return Object.keys(refined).length > 0 ? refined : undefined
}

/**
 * Resolve the group ratio used by model square summary prices.
 *
 * When no specific group is selected, the model square shows the best price
 * available to the viewer. When a group filter is active, it shows that
 * group's price instead.
 */
export function getDisplayGroupRatio(
  model: PricingModel,
  selectedGroup?: string
): number {
  const modelEnableGroups = Array.isArray(model.enable_groups)
    ? model.enable_groups
    : []
  const groupRatio = model.group_ratio || {}

  if (
    selectedGroup &&
    selectedGroup !== FILTER_ALL &&
    modelEnableGroups.includes(selectedGroup)
  ) {
    return getConfiguredGroupRatio(groupRatio, selectedGroup)
  }

  if (modelEnableGroups.length === 0) {
    return 1
  }

  let minRatio = Number.POSITIVE_INFINITY

  for (const group of modelEnableGroups) {
    const ratio = groupRatio[group]
    if (
      typeof ratio === 'number' &&
      Number.isFinite(ratio) &&
      ratio < minRatio
    ) {
      minRatio = ratio
    }
  }

  return minRatio === Number.POSITIVE_INFINITY ? 1 : minRatio
}

/**
 * Replace model placeholder in endpoint path
 */
export function replaceModelInPath(path: string, modelName: string): string {
  return path.replaceAll('{model}', modelName)
}

/**
 * Check if model is token-based pricing
 */
export function isTokenBasedModel(model: PricingModel): boolean {
  return model.quota_type === QUOTA_TYPE_VALUES.TOKEN
}

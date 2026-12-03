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
 * The clients a pricing group can be restricted to, in console order. The
 * identifiers are the ones pkg/clientdetect stores, so they must not be
 * renamed without changing the backend.
 */
export const GROUP_CLIENTS = [
  { value: 'codex', label: 'Codex' },
  { value: 'claude_code', label: 'Claude Code' },
  { value: 'deepseek_harness', label: 'DeepSeek Harness' },
  { value: 'hermes', label: 'Hermes' },
] as const

export type GroupClientValue = (typeof GROUP_CLIENTS)[number]['value']

/** Comma separated client identifiers, empty when the group admits every client. */
export function groupClientLimitsToText(clients: string[]): string {
  return clients.filter(Boolean).join(',')
}

/** Human labels for a stored value, keeping unknown values verbatim. */
export function groupClientLimitLabels(
  value: string,
  translate: (key: string) => string
): string[] {
  return (value || '')
    .split(',')
    .map((client) => client.trim())
    .filter(Boolean)
    .map((client) => {
      const known = GROUP_CLIENTS.find((entry) => entry.value === client)
      return known ? translate(known.label) : client
    })
}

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
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { Channel } from '../types'

type ChannelTokenUsageSummaryProps = {
  channel: Channel
  className?: string
  labelClassName?: string
}

/**
 * ChannelTokenUsageSummary lists the token capacity of each window the channel
 * restricts. A window whose limit is unset or zero is unrestricted and has no
 * capacity to report, so it is left out: a channel limited only per day shows a
 * single figure instead of two empty ones.
 */
export function ChannelTokenUsageSummary(props: ChannelTokenUsageSummaryProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const windows = [
    {
      key: 'day',
      label: t('Today'),
      limit: props.channel.token_limit_day ?? 0,
      used: props.channel.token_used_day ?? 0,
    },
    {
      key: 'week',
      label: t('This week'),
      limit: props.channel.token_limit_week ?? 0,
      used: props.channel.token_used_week ?? 0,
    },
    {
      key: 'month',
      label: t('This month'),
      limit: props.channel.token_limit_month ?? 0,
      used: props.channel.token_used_month ?? 0,
    },
  ].filter((window) => window.limit > 0)

  if (windows.length === 0) {
    return null
  }

  return (
    <div
      className={
        props.className ?? 'flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1'
      }
      aria-label={t('Token usage')}
    >
      <span
        className={
          props.labelClassName ??
          'text-muted-foreground text-[11px] font-medium select-none'
        }
      >
        {t('Token usage')}
      </span>
      {windows.map((window) => (
        <span
          key={window.key}
          data-exhausted={window.used >= window.limit || undefined}
          className='text-xs tabular-nums'
          title={t('{{window}} window: {{used}} of {{limit}} tokens used', {
            window: window.label,
            used: formatNumber(window.used, locale),
            limit: formatNumber(window.limit, locale),
          })}
        >
          <span className='text-muted-foreground'>{window.label}</span>{' '}
          <span
            className={
              window.used >= window.limit ? 'text-destructive' : undefined
            }
          >
            {formatNumber(window.used, locale)}
          </span>
          {' / '}
          <span>{formatNumber(window.limit, locale)}</span>
        </span>
      ))}
    </div>
  )
}

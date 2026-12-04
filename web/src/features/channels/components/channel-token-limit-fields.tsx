import type { UseFormReturn } from 'react-hook-form'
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

import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import type { ChannelFormValues } from '../lib/channel-form'

type TokenLimitWindow =
  | 'token_limit_day'
  | 'token_limit_week'
  | 'token_limit_month'

type ChannelTokenLimitFieldsProps = {
  form: UseFormReturn<ChannelFormValues>
  disabled?: boolean
}

const WINDOWS: Array<{
  name: TokenLimitWindow
  labelKey: string
  descriptionKey: string
}> = [
  {
    name: 'token_limit_day',
    labelKey: 'Daily token limit',
    descriptionKey:
      'Tokens this channel may serve per day, reset daily at the configured usage window hour',
  },
  {
    name: 'token_limit_week',
    labelKey: 'Weekly token limit',
    descriptionKey:
      'Tokens this channel may serve per week, reset Monday at the configured usage window hour',
  },
  {
    name: 'token_limit_month',
    labelKey: 'Monthly token limit',
    descriptionKey:
      'Tokens this channel may serve per month, reset on the 1st at the configured usage window hour',
  },
]

/**
 * ChannelTokenLimitFields edits the token allowance of one channel. Input,
 * output and cached tokens all count, and a window left empty or zero is
 * unrestricted, so clearing a field is how a limit is lifted.
 */
export function ChannelTokenLimitFields(props: ChannelTokenLimitFieldsProps) {
  const { t } = useTranslation()

  return (
    <fieldset disabled={props.disabled} className='space-y-4'>
      {WINDOWS.map((window) => (
        <FormField
          key={window.name}
          control={props.form.control}
          name={window.name}
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t(window.labelKey)}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  step={1}
                  placeholder={t('Unlimited')}
                  value={field.value ?? 0}
                  onChange={(event) => {
                    const parsed = Number.parseInt(event.target.value, 10)
                    field.onChange(
                      Number.isFinite(parsed) && parsed > 0 ? parsed : 0
                    )
                  }}
                />
              </FormControl>
              <FormDescription>{t(window.descriptionKey)}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      ))}
      <p className='text-muted-foreground text-xs'>
        {t(
          'Input, output and cached tokens all count toward these limits. Leave a window empty to let this channel use it without a cap.'
        )}
      </p>
    </fieldset>
  )
}

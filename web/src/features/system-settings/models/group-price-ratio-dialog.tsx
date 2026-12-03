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
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  FormDescription,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import {
  GROUP_PRICE_COMPONENTS,
  type GroupPriceComponent,
  type GroupPriceRatios,
} from './group-price-components'

type GroupPriceRatioDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  groupName: string
  /** The group's total ratio, used for components the group does not refine. */
  totalRatio: string
  value: GroupPriceRatios
  onSave: (ratios: GroupPriceRatios) => void
}

/**
 * GroupPriceRatioDialog refines one group's multiplier per price component.
 * Each field starts at the component's explicit value, or the group's total when
 * the component is unset, so editing never silently drops a component to zero.
 */
export function GroupPriceRatioDialog(props: GroupPriceRatioDialogProps) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<Record<string, string>>({})

  useEffect(() => {
    if (!props.open) return
    const next: Record<string, string> = {}
    for (const component of GROUP_PRICE_COMPONENTS) {
      const explicit = props.value[component.value]
      next[component.value] =
        explicit === undefined ? props.totalRatio : String(explicit)
    }
    setDraft(next)
  }, [props.open, props.totalRatio, props.value])

  const updateComponent = (component: GroupPriceComponent, raw: string) => {
    setDraft((current) => ({ ...current, [component]: raw }))
  }

  const handleSave = () => {
    const ratios: GroupPriceRatios = {}
    for (const component of GROUP_PRICE_COMPONENTS) {
      const raw = (draft[component.value] ?? '').trim()
      if (raw === '') continue
      const parsed = Number(raw)
      if (!Number.isFinite(parsed) || parsed < 0) continue
      ratios[component.value] = parsed
    }
    props.onSave(ratios)
    props.onOpenChange(false)
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Price ratio refinement')}
      description={t(
        'Set the multiplier for each price component of group "{{group}}". A component left empty falls back to the group total of {{total}}.',
        { group: props.groupName, total: props.totalRatio }
      )}
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={handleSave}>{t('Save changes')}</Button>
        </>
      }
    >
      <div className='space-y-4 py-2'>
        {GROUP_PRICE_COMPONENTS.map((component) => (
          <FormItem key={component.value}>
            <FormLabel htmlFor={`group-price-${component.value}`}>
              {t(component.label)}
            </FormLabel>
            <Input
              id={`group-price-${component.value}`}
              type='number'
              min={0}
              step={0.0001}
              value={draft[component.value] ?? ''}
              onChange={(event) =>
                updateComponent(component.value, event.target.value)
              }
            />
            <FormDescription>{t(component.description)}</FormDescription>
          </FormItem>
        ))}
        <p className='text-muted-foreground text-xs'>
          {t(
            'Only components your models actually price are charged, so leaving a cache ratio set does not charge a model that has no cache price.'
          )}
        </p>
      </div>
    </Dialog>
  )
}

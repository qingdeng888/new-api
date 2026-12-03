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
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Checkbox } from '@/components/ui/checkbox'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'

import { GROUP_CLIENTS } from './group-clients'

type GroupClientLimitsDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  groupName: string
  /** Comma separated clients this group admits; empty means every client. */
  value: string
  onSave: (value: string) => void
}

/**
 * GroupClientLimitsDialog edits which clients a pricing group admits. An empty
 * selection means no restriction, which is also how a group starts out.
 */
export function GroupClientLimitsDialog(props: GroupClientLimitsDialogProps) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState<string[]>([])

  useEffect(() => {
    if (!props.open) return
    setSelected(
      (props.value || '')
        .split(',')
        .map((client) => client.trim())
        .filter(Boolean)
    )
  }, [props.open, props.value])

  const clientOptions = useMemo(
    () => GROUP_CLIENTS.map((client) => ({ ...client, label: t(client.label) })),
    [t]
  )

  const toggleClient = (client: string, checked: boolean) => {
    setSelected((current) =>
      checked
        ? [...new Set([...current, client])]
        : current.filter((item) => item !== client)
    )
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Client restrictions')}
      description={t(
        'Choose the clients allowed to call models billed as group "{{group}}". With none selected, every client is allowed.',
        { group: props.groupName }
      )}
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button
            onClick={() => {
              props.onSave(selected.join(','))
              props.onOpenChange(false)
            }}
          >
            {t('Save changes')}
          </Button>
        </>
      }
    >
      <div className='space-y-3 py-2'>
        {clientOptions.map((client) => (
          <div key={client.value} className='flex items-center gap-3'>
            <Checkbox
              id={`group-client-${client.value}`}
              checked={selected.includes(client.value)}
              onCheckedChange={(checked) =>
                toggleClient(client.value, checked === true)
              }
            />
            <Label
              htmlFor={`group-client-${client.value}`}
              className='cursor-pointer font-normal'
            >
              {client.label}
            </Label>
          </div>
        ))}
        <p className='text-muted-foreground text-xs'>
          {t(
            'Clients this gateway cannot identify are refused while a restriction is set.'
          )}
        </p>
      </div>
    </Dialog>
  )
}

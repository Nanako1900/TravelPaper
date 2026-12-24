import { useState } from 'react'
import { useItineraryDay } from '@/api/days'
import { BottomSheet, Button, Choice, FieldGroup, FormFields } from '@/components/ui'
import { album } from '@/copy/album'
import type { Place } from './grouping'

interface Props {
  open: boolean
  bookId: string
  /** The trip's days with their labels (第1天 3/4). */
  days: { date: string; label: string }[]
  mode: 'upload' | 'move'
  title: string
  initial: Place
  busy?: boolean
  onClose: () => void
  onPick: (place: Place) => void
}

function Places({
  bookId,
  date,
  value,
  onChange,
}: {
  bookId: string
  date: string
  value: Place
  onChange: (p: Place) => void
}) {
  const day = useItineraryDay(bookId, date)
  const items = day.data?.items ?? []
  return (
    <FieldGroup legend={album.dest.pickPlace}>
      <div className="flex flex-wrap gap-2">
        <Choice
          type="radio"
          name="album-place"
          checked={value.kind === 'day'}
          label={album.dest.dayOnly}
          onChange={() => onChange({ kind: 'day', date })}
        />
        {items.map((it) => (
          <Choice
            key={it.id}
            type="radio"
            name="album-place"
            checked={value.kind === 'item' && value.itemId === it.id}
            label={it.title}
            onChange={() => onChange({ kind: 'item', date, itemId: it.id })}
          />
        ))}
      </div>
      {day.isPending && <p className="m-0 text-secondary text-ink-3">{album.dest.loadingPlaces}</p>}
    </FieldGroup>
  )
}

/** 传到哪里 / 把 N 张移到: a day, then optionally one of its 景点. */
export function DestinationSheet({ open, bookId, days, mode, title, initial, busy, onClose, onPick }: Props) {
  const [value, setValue] = useState<Place>(initial)
  const date = value.kind === 'day' || value.kind === 'item' ? value.date : null
  return (
    <BottomSheet
      open={open}
      onClose={onClose}
      title={title}
      footer={
        <Button variant="primary" block busy={busy} onClick={() => onPick(value)}>
          {mode === 'move' ? album.dest.move : album.dest.confirm}
        </Button>
      }
    >
      <FormFields saving={busy ?? false} className="flex flex-col gap-4">
        <FieldGroup legend={album.dest.pickDay}>
          <div className="flex flex-wrap gap-2">
            {mode === 'upload' ? (
              <Choice
                type="radio"
                name="album-day"
                checked={value.kind === 'auto'}
                label={album.dest.auto}
                onChange={() => setValue({ kind: 'auto' })}
              />
            ) : (
              <Choice
                type="radio"
                name="album-day"
                checked={value.kind === 'unsorted'}
                label={album.dest.unsorted}
                onChange={() => setValue({ kind: 'unsorted' })}
              />
            )}
            {days.map((d) => (
              <Choice
                key={d.date}
                type="radio"
                name="album-day"
                checked={date === d.date}
                label={d.label}
                onChange={() => setValue({ kind: 'day', date: d.date })}
              />
            ))}
          </div>
        </FieldGroup>
        {date && <Places bookId={bookId} date={date} value={value} onChange={setValue} />}
      </FormFields>
    </BottomSheet>
  )
}

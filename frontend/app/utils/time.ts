const dateTime = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'medium' })
const calendarDate = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeZone: 'UTC' })
const relativeTime = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })
const dateOnly = /^\d{4}-\d{2}-\d{2}$/
const day = 24 * 60 * 60
const timeUnits = [
  ['year', 365 * day],
  ['month', 30 * day],
  ['week', 7 * day],
  ['day', day],
  ['hour', 60 * 60],
  ['minute', 60],
  ['second', 1],
] as const

export const formatExactTime = (value: string): string => {
  const timestamp = Date.parse(value)
  if (Number.isNaN(timestamp)) {
    return ''
  }
  return (dateOnly.test(value) ? calendarDate : dateTime).format(timestamp)
}

export const formatRelativeTime = (value: string, now: number): string => {
  const timestamp = Date.parse(value)
  if (Number.isNaN(timestamp)) {
    return ''
  }

  const calendar = dateOnly.test(value)
  const current = now / 1000
  const reference = calendar ? Math.floor(current / day) * day : current
  const diff = Math.round(timestamp / 1000 - reference)
  const smallestUnit = calendar ? 'day' : 'second'

  for (const [unit, seconds] of timeUnits) {
    if (seconds <= Math.abs(diff) || smallestUnit === unit) {
      return relativeTime.format(Math.round(diff / seconds), unit)
    }
  }
  return relativeTime.format(0, smallestUnit)
}

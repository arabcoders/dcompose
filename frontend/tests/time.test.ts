import { expect, test } from 'bun:test'
import { formatExactTime, formatRelativeTime } from '../app/utils/time'

test('timestamp offsets and elapsed time', () => {
  const stamp = '2026-11-03T03:39:58+03:00'
  const utc = '2026-11-03T00:39:58Z'
  const now = Date.parse(utc) + 38000
  expect(formatExactTime(stamp)).toBe(formatExactTime(utc))
  expect(formatRelativeTime(stamp, now)).toBe(formatRelativeTime(utc, now))
  expect(formatRelativeTime(stamp, now)).not.toBe(formatRelativeTime(stamp, now + 1000))
})

test('calendar dates change at UTC midnight', () => {
  const date = '2026-11-03'
  const midnight = Date.parse(date)
  const today = formatRelativeTime(date, midnight)
  expect(formatRelativeTime(date, midnight + 86399999)).toBe(today)
  expect(formatRelativeTime(date, midnight + 86400000)).not.toBe(today)
})

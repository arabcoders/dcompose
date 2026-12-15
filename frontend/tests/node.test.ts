import { describe, expect, test } from 'bun:test'
import { formatAgentUptime, formatAgentVersion, formatMemoryBytes } from '../app/utils/node'

describe('Node details', () => {
  test('agent version', () => {
    const health = { status: 'ok', api_version: 1, version: 'dev' }
    const build = { ...health, commit_sha: '123456789abcdef0123456789abcdef012345678' }
    expect(formatAgentVersion(build)).toBe('dev 1234567')
    expect(formatAgentVersion({ ...build, version: 'master' })).toBe('master 1234567')
    expect(formatAgentVersion({ ...build, version: 'v1.2.3', branch: 'master' })).toBe('v1.2.3')
    expect(formatAgentVersion(health)).toBe('dev')
    expect(formatAgentVersion({ ...health, commit_sha: 'unknown' })).toBe('dev')
  })

  test('memory capacity', () => {
    expect(formatMemoryBytes(0)).toBe('0 B')
    expect(formatMemoryBytes(1024)).toBe('1 KiB')
    expect(formatMemoryBytes(16 * 1024 ** 3)).toBe('16 GiB')
    expect(formatMemoryBytes(1.25 * 1024 ** 4)).toBe('1.3 TiB')
  })

  test('agent uptime', () => {
    const started = '2026-10-25T09:00:00Z'
    expect(formatAgentUptime(started, Date.parse(started))).toBe('0h 0m')
    expect(formatAgentUptime(started, Date.parse('2026-10-26T11:03:00Z'))).toBe('1d 2h 3m')
    const unavailable = formatAgentUptime('invalid')
    expect(unavailable).not.toBe('')
    expect(unavailable).not.toContain('NaN')
    expect(formatAgentUptime(started, Date.parse('2026-10-25T08:00:00Z'))).toBe(unavailable)
  })
})

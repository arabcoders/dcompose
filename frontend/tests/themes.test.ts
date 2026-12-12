import { expect, test } from 'bun:test'
import { catalog, defaultTheme, themes, themeStartupScript } from '../modules/themes/catalog'
import { contrast, mix, modes, resolvePalette } from '../modules/themes/palette'

test('catalog IDs are unique', () => {
  const ids = [defaultTheme, ...catalog.map(({ id }) => id)]
  expect(new Set(ids).size).toBe(ids.length)
  expect(ids.every((id) => /^[a-z0-9-]+$/.test(id))).toBe(true)
})

test('startup applies only saved catalog themes', () => {
  const startup = new Function('localStorage', 'document', themeStartupScript())
  for (const saved of ['alabaster', defaultTheme, 'removed-theme', null]) {
    const dataset = {}
    startup(
      { getItem: (key: string) => ('dcompose:theme' === key ? saved : null) },
      { documentElement: { dataset } },
    )
    expect(dataset).toEqual('alabaster' === saved ? { dcomposeTheme: saved } : {})
  }
})

for (const theme of themes) {
  for (const mode of modes) {
    test(`${theme.name} ${mode} contrast`, () => {
      const tokens = resolvePalette(theme[mode], mode)
      const surfaces = [tokens.background, tokens.muted, tokens.panel, tokens.selected]

      for (const color of Object.values(tokens)) {
        expect(color).toMatch(/^#[0-9a-f]{6}$/i)
      }
      for (const surface of surfaces) {
        expect(contrast(tokens.foreground, surface)).toBeGreaterThanOrEqual(7)
        expect(contrast(tokens['text-muted'], surface)).toBeGreaterThanOrEqual(4.5)
        expect(contrast(tokens['text-dimmed'], surface)).toBeGreaterThanOrEqual(4.5)
        for (const key of ['action', 'secondary', 'info', 'success', 'warning', 'error'] as const) {
          expect(contrast(tokens[key], mix(surface, tokens[key], 0.15))).toBeGreaterThanOrEqual(4.5)
          expect(
            contrast(tokens.background, mix(surface, tokens[key], 0.75)),
          ).toBeGreaterThanOrEqual(4.5)
        }
        expect(contrast(tokens.border, surface)).toBeGreaterThanOrEqual(3)
        expect(contrast(tokens['border-strong'], surface)).toBeGreaterThanOrEqual(3)
      }
      expect(new Set([tokens.info, tokens.warning, tokens.error, tokens.success]).size).toBe(4)
      for (const key of ['mascot-primary', 'mascot-secondary'] as const) {
        expect(contrast(tokens[key], '#201D32')).toBeGreaterThanOrEqual(3)
        expect(contrast(tokens[key], '#F7EDF1')).toBeGreaterThanOrEqual(3)
      }
    })
  }
}

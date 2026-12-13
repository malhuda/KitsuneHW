import { useState } from 'react'
import { renderToString } from 'react-dom/server'
import Settings from '../src/features/Settings'
import { dicts, type Locale } from '../src/i18n'
import type { Theme } from '../src/hooks/usePreferences'

// Self-check: every locale/theme renders its own localized labels, radios are
// grouped per fieldset with the current value checked, and TypeUI styling applied.
function Harness({ locale, theme }: { locale: Locale; theme: Theme }) {
  const [l, setLocale] = useState<Locale>(locale)
  const [tm, setTheme] = useState<Theme>(theme)
  return <Settings locale={l} setLocale={setLocale} theme={tm} setTheme={setTheme} t={dicts[l]} onExport={() => {}} />
}

const expected = {
  en: { title: 'Settings', locales: ['English', 'Indonesian', 'Japanese'], themes: ['Light', 'Dark', 'System'] },
  id: { title: 'Pengaturan', locales: ['Inggris', 'Indonesia', 'Jepang'], themes: ['Terang', 'Gelap', 'Sistem'] },
  ja: { title: '設定', locales: ['英語', 'インドネシア語', '日本語'], themes: ['ライト', 'ダーク', 'システム'] },
} as const

const results: Record<string, boolean> = {}
for (const locale of ['en', 'id', 'ja'] as const) {
  for (const theme of ['light', 'dark', 'system'] as const) {
    const html = renderToString(<Harness locale={locale} theme={theme} />)
    const e = expected[locale]
    const checked = (html.match(/checked=""/g) || []).length
    results[`${locale}/${theme}`] =
      html.includes(e.title) &&
      e.locales.every((s) => html.includes(s)) &&
      e.themes.every((s) => html.includes(s)) &&
      checked === 2 && // one locale radio + one theme radio
      html.includes(`value="${theme}"`) &&
      /class="[^"]*sc-/.test(html) && // TypeUI styled-components output
      html.includes('name="locale"') &&
      html.includes('name="theme"')
  }
}

console.log(JSON.stringify(results, null, 2))
if (Object.values(results).some((ok) => !ok)) process.exit(1)

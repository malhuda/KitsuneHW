import { Download } from 'lucide-react'
import { Theme, ThemeProvider } from '@independent-software/typeui/styles/Theme'
import { Checkbox } from '@independent-software/typeui/controls/Checkbox'
import { Input } from '@independent-software/typeui/controls/Input'
import { useAlertThresholds } from '../lib/alertsStore'
import type { AlertThresholds } from '../lib/alerts'
import type { Locale, T } from '../i18n'
import type { Theme as ThemeMode } from '../hooks/usePreferences'
import { pushToast } from '../lib/toast'

// Map TypeUI colors onto the app palette so the control follows light/dark CSS vars.
const typeTheme = {
  ...Theme,
  background: 'var(--panel)',
  fontColor: 'var(--text)',
  normalColor: 'var(--line)',
  primaryColor: 'var(--accent)',
  radius: 6,
}

interface Props {
  locale: Locale
  setLocale: (locale: Locale) => void
  theme: ThemeMode
  setTheme: (theme: ThemeMode) => void
  t: T
  onExport: () => void
}

const locales: Locale[] = ['en', 'id', 'ja']
const themes: ThemeMode[] = ['light', 'dark', 'system']
const fields = ['cpu', 'mem', 'diskFree', 'battery', 'temp'] as const

const names: Record<Locale, Record<Locale, string>> = {
  en: { en: 'English', id: 'Indonesian', ja: 'Japanese' },
  id: { en: 'Inggris', id: 'Indonesia', ja: 'Jepang' },
  ja: { en: '英語', id: 'インドネシア語', ja: '日本語' },
}

const themeNames: Record<Locale, Record<ThemeMode, string>> = {
  en: { light: 'Light', dark: 'Dark', system: 'System' },
  id: { light: 'Terang', dark: 'Gelap', system: 'Sistem' },
  ja: { light: 'ライト', dark: 'ダーク', system: 'システム' },
}

function Section({ title, hint, children }: { title: string; hint: string; children: React.ReactNode }) {
  return (
    <section className="panel" style={{ marginBottom: 16 }}>
      <div className="panel-head"><div><h2>{title}</h2><p>{hint}</p></div></div>
      {children}
    </section>
  )
}

export default function Settings({ locale, setLocale, theme, setTheme, t, onExport }: Props) {
  const text = t.settings
  const [thresholds, setThresholds] = useAlertThresholds()

  return (
    <div>
      <div className="pagehead">
        <div>
          <div className="label" style={{ marginBottom: 3 }}>{t.common.systemWorkspace}</div>
          <h1>{text.title}</h1>
          <p>{text.subtitle}</p>
        </div>
      </div>

      <ThemeProvider theme={typeTheme}>
        <Section title={text.appearance} hint={text.appearanceHint}>
          <div className="settings-row">
            <div><h3>{text.theme}</h3><p>{text.appearanceHint}</p></div>
            <div className="row wrap" style={{ gap: 14 }}>
              {themes.map((value) => (
                <Checkbox key={value} radio type="circle" name="theme" value={value}
                  checked={theme === value} label={themeNames[locale][value]} onChange={() => setTheme(value)} />
              ))}
            </div>
          </div>
        </Section>

        <Section title={text.language} hint={text.monitoringHint}>
          <div className="settings-row">
            <div><h3>{text.language}</h3><p>{text.monitoringHint}</p></div>
            <div className="row wrap" style={{ gap: 14 }}>
              {locales.map((value) => (
                <Checkbox key={value} radio type="circle" name="locale" value={value}
                  checked={locale === value} label={names[locale][value]} onChange={() => setLocale(value)} />
              ))}
            </div>
          </div>
        </Section>

        <Section title={text.alerts} hint={text.alertsHint}>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit,minmax(190px,1fr))', gap: 12, padding: 16 }}>
            {fields.map((key) => (
              <label key={key} style={{ display: 'grid', gap: 4, fontSize: 11 }}>
                <span className="muted">{text.thresholds[key]}</span>
                <Input
                  name={`threshold-${key}`}
                  value={thresholds[key]}
                  onChange={(v) => {
                    const n = Number.parseFloat(String(v))
                    if (Number.isFinite(n)) setThresholds({ [key]: n as AlertThresholds[typeof key] })
                  }}
                />
              </label>
            ))}
          </div>
        </Section>
      </ThemeProvider>

      <Section title={text.data} hint={text.dataHint}>
        <div className="settings-row">
          <div><h3>{text.exportSample}</h3><p>{text.exportHint}</p></div>
          <button type="button" className="btn" onClick={onExport}><Download aria-hidden /> CSV / JSON / HTML</button>
        </div>
        <div className="settings-row">
          <div><h3>{text.resetFavorites}</h3><p>{text.resetFavoritesHint}</p></div>
          <button
            type="button"
            className="btn"
            onClick={() => { localStorage.removeItem('kitsune.favs'); pushToast(text.clearDone) }}
          >
            {text.clear}
          </button>
        </div>
      </Section>
    </div>
  )
}

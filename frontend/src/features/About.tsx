import { ShieldCheck, TriangleAlert } from 'lucide-react'
import type { T } from '../i18n'

export default function About({ t }: { t: T }) {
  return (
    <div>
      <div className="pagehead"><div>
        <div className="label">{t.common.systemWorkspace}</div>
        <h1>{t.about.title}</h1><p>{t.about.subtitle}</p>
      </div></div>
      <section className="panel pad" style={{ marginBottom: 16 }}>
        <div className="row wrap" style={{ gap: 18 }}>
          <img className="about-logo" src="/logo.png" alt="KitsuneHW" />
          <div className="grow" style={{ minWidth: 220 }}>
            <h2>Kitsune<span className="accent">HW</span></h2>
            <p>{t.about.description}</p>
            <p>{t.about.author}: <strong>M. Alhuda, S.Kom</strong> · Indonesia</p>
            <p>{t.about.references}: HWiNFO, CPU-Z, GPU-Z</p>
            <small>{t.about.version} 0.1.0</small>
          </div>
        </div>
      </section>
      <div className="device-grid">
        <section className="panel pad">
          <h2 className="row"><ShieldCheck size={16} aria-hidden />{t.about.privacy}</h2>
          <p className="muted">{t.about.privacyText}</p>
        </section>
        <section className="panel pad">
          <h2 className="row"><TriangleAlert size={16} aria-hidden />{t.about.limits}</h2>
          <p className="muted">{t.about.limitsText}</p>
        </section>
      </div>
    </div>
  )
}

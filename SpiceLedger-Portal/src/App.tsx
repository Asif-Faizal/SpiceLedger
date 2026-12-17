import { lazy, Suspense, useEffect, useState, type FormEvent } from 'react'
import { getSession, isAdmin, login, logout, onSessionChange } from './lib/auth'
import { LiveProvider, useLive } from './lib/live'
const Auctions = lazy(() => import('./pages/Auctions'))
const Grades = lazy(() => import('./pages/Grades'))
const History = lazy(() => import('./pages/History'))
const Logs = lazy(() => import('./pages/Logs'))
const Overview = lazy(() => import('./pages/Overview'))
const Sources = lazy(() => import('./pages/Sources'))
const Sync = lazy(() => import('./pages/Sync'))

const PAGES = [
  { id: 'overview', label: 'Overview', el: Overview },
  { id: 'auctions', label: 'Auction Data', el: Auctions },
  { id: 'history', label: 'Price History', el: History },
  { id: 'grades', label: 'Grade Prices', el: Grades },
  { id: 'sync', label: 'Synchronization', el: Sync },
  { id: 'sources', label: 'Source Monitoring', el: Sources },
  { id: 'logs', label: 'Logs', el: Logs },
]

function useHashRoute() {
  const read = () => window.location.hash.replace(/^#\/?/, '') || 'overview'
  const [route, setRoute] = useState(read)
  useEffect(() => {
    const on = () => setRoute(read())
    window.addEventListener('hashchange', on)
    return () => window.removeEventListener('hashchange', on)
  }, [])
  return route
}

function LiveIndicator() {
  const { state } = useLive()
  const label = state === 'open' ? 'live' : state
  return <span className={`live ${state}`} title="Server-Sent Events connection"><i />{label}</span>
}

function Shell({ onLogout, name }: { onLogout: () => void; name: string }) {
  const route = useHashRoute()
  const page = PAGES.find((p) => p.id === route) ?? PAGES[0]
  const Page = page.el
  const [menu, setMenu] = useState(false)
  return (
    <div className="shell">
      <aside className={menu ? 'open' : ''}>
        <div className="brand">
          <span className="logo">◉</span>
          <div><b>Pulse Desk</b><small>SpiceLedger market intelligence</small></div>
        </div>
        <nav>
          {PAGES.map((p) => (
            <a key={p.id} href={`#/${p.id}`} className={p.id === page.id ? 'active' : ''} onClick={() => setMenu(false)}>{p.label}</a>
          ))}
        </nav>
        <p className="readonly">Read-only. Collection, validation, scheduling and publishing run automatically in the backend.</p>
      </aside>
      <main>
        <header className="top">
          <button className="menu" onClick={() => setMenu(!menu)} aria-label="Menu">☰</button>
          <h1>{page.label}</h1>
          <div className="top-right">
            <LiveIndicator />
            <span className="who">{name}</span>
            <button className="ghost" onClick={onLogout}>Sign out</button>
          </div>
        </header>
        <div className="content"><Suspense fallback={<div className="loading">Loading…</div>}><Page /></Suspense></div>
        <footer>All times in Asia/Kolkata (IST). Prices in ₹/kg. Small cardamom e-auctions.</footer>
      </main>
    </div>
  )
}

function Login() {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await login(email, password)
    } catch (err) {
      setError((err as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="login">
      <form onSubmit={submit} className="card">
        <div className="brand"><span className="logo">◉</span><div><b>Pulse Desk</b><small>Sign in with your SpiceLedger admin account</small></div></div>
        <label>Email<input type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} /></label>
        <label>Password<input type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} /></label>
        {error && <div className="error-box" role="alert">{error}</div>}
        <button type="submit" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</button>
      </form>
    </div>
  )
}

export default function App() {
  const [session, setSession] = useState(getSession())
  useEffect(() => onSessionChange(setSession), [])
  if (!session || !isAdmin(session.account)) return <Login />
  return (
    <LiveProvider key={session.account.id}>
      <Shell name={session.account.name || session.account.email} onLogout={() => void logout()} />
    </LiveProvider>
  )
}


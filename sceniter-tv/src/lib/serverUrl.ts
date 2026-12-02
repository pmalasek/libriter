// Adresa serveru – pravidla jsou sdílená s mobilem (core-shared/src/serverUrl.ts):
// zadané schéma platí přesně, místní adresa bez schématu zkusí https a pak
// http, veřejná jen https.
export { displayServer, hasServerScheme, isInsecure, isLocalHost, serverCandidates } from 'sceniter-shared'

/** Odpovídá na adrese server Libriter/Sceniter? (veřejné nastavení přihlášení) */
export async function isServer(url: string): Promise<boolean> {
  const abort = new AbortController()
  const timer = setTimeout(() => abort.abort(), 6000)
  try {
    const res = await fetch(`${url}/api/v1/auth/config`, { signal: abort.signal })
    const body: unknown = await res.json()
    return res.ok && !!body && typeof body === 'object' && 'registration_enabled' in body
  } catch {
    return false
  } finally {
    clearTimeout(timer)
  }
}

function wsHost(): string {
  const env = import.meta.env.VITE_WS_URL as string | undefined
  if (env) return env
  // Dev: go through Vite proxy (/ws -> :3856) so admin desk works on :3857.
  if (import.meta.env.DEV) {
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    return `${proto}://${location.host}/ws`
  }
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  const host = location.hostname || '127.0.0.1'
  return `${proto}://${host}:3856/ws`
}

function apiBase(): string {
  const env = import.meta.env.VITE_API_BASE as string | undefined
  if (env) return env
  return ''
}

export const config = {
  wsUrl: wsHost,
  apiBase,
}

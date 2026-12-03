function wsHost(): string {
  const env = import.meta.env.VITE_WS_URL as string | undefined
  if (env) return env
  // Same-origin /ws (HTTP gateway upgrades it). Works for Vite proxy and published apps.
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  return `${proto}://${location.host}/ws`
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

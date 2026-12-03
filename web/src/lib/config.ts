function wsHost(): string {
  const env = import.meta.env.VITE_WS_URL as string | undefined
  if (env) return env
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  // gnet IM gateway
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

import type { Envelope } from './types'

type Handler = (env: Envelope) => void

export class ImSocket {
  private ws: WebSocket | null = null
  private url: string
  private handlers = new Set<Handler>()
  private queue: string[] = []
  private retry = 0
  private closed = false
  status: 'idle' | 'connecting' | 'open' | 'closed' = 'idle'

  constructor(url: string) {
    this.url = url
  }

  connect() {
    this.closed = false
    this.status = 'connecting'
    const ws = new WebSocket(this.url)
    this.ws = ws
    ws.onopen = () => {
      this.status = 'open'
      this.retry = 0
      while (this.queue.length) {
        ws.send(this.queue.shift()!)
      }
    }
    ws.onmessage = (ev) => {
      try {
        const env = JSON.parse(String(ev.data)) as Envelope
        this.handlers.forEach((h) => h(env))
      } catch {
        /* ignore */
      }
    }
    ws.onclose = () => {
      this.status = 'closed'
      if (!this.closed) {
        const delay = Math.min(8000, 500 * 2 ** this.retry++)
        setTimeout(() => this.connect(), delay)
      }
    }
    ws.onerror = () => {
      ws.close()
    }
  }

  on(handler: Handler) {
    this.handlers.add(handler)
    return () => this.handlers.delete(handler)
  }

  send(env: Partial<Envelope>) {
    const payload = JSON.stringify({
      id: crypto.randomUUID(),
      ts: Date.now(),
      ...env,
    })
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(payload)
    } else {
      this.queue.push(payload)
    }
  }

  close() {
    this.closed = true
    this.ws?.close()
  }
}

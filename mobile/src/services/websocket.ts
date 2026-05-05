export type WsStatus = 'disconnected' | 'connecting' | 'connected';

export type WsEvent =
  | { event: 'device:bind_success'; data: { device_token: string; device_id: string } }
  | { event: 'device:bind_error'; data: { error: string } }
  | { event: 'status_change'; data: { status: WsStatus } };

type Listener = (event: WsEvent) => void;

class WebSocketService {
  private ws: WebSocket | null = null;
  private listeners: Set<Listener> = new Set();
  private status: WsStatus = 'disconnected';
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private serverUrl: string = '';
  private deviceToken: string | null = null;

  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  private emit(event: WsEvent) {
    this.listeners.forEach(l => l(event));
  }

  private setStatus(status: WsStatus) {
    this.status = status;
    this.emit({ event: 'status_change', data: { status } });
  }

  getStatus(): WsStatus {
    return this.status;
  }

  connect(serverUrl: string, deviceToken: string) {
    this.serverUrl = serverUrl;
    this.deviceToken = deviceToken;
    this.open();
  }

  connectForBind(serverUrl: string) {
    this.serverUrl = serverUrl;
    this.deviceToken = null;
    this.open();
  }

  disconnect() {
    if (this.reconnectTimer) clearTimeout(this.reconnectTimer);
    this.ws?.close();
    this.ws = null;
    this.setStatus('disconnected');
  }

  private open() {
    if (this.ws) {
      this.ws.onclose = null;
      this.ws.close();
    }

    const url = this.buildUrl();
    this.setStatus('connecting');
    this.ws = new WebSocket(url);

    this.ws.onopen = () => {
      this.setStatus('connected');
    };

    this.ws.onclose = () => {
      this.setStatus('disconnected');
      if (this.deviceToken) {
        this.scheduleReconnect();
      }
    };

    this.ws.onerror = () => {
      this.setStatus('disconnected');
    };

    this.ws.onmessage = (e: MessageEvent) => {
      try {
        const msg = JSON.parse(e.data) as { event: string; data: unknown };
        if (
          msg.event === 'device:bind_success' ||
          msg.event === 'device:bind_error'
        ) {
          this.emit(msg as WsEvent);
        }
      } catch {}
    };
  }

  private buildUrl(): string {
    const base = this.serverUrl.replace(/^http/, 'ws');
    const token = this.deviceToken ? `?token=${this.deviceToken}` : '';
    return `${base}/ws${token}`;
  }

  private scheduleReconnect() {
    this.reconnectTimer = setTimeout(() => {
      if (this.deviceToken) this.open();
    }, 5000);
  }

  send(event: string, data: unknown) {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ event, data }));
    }
  }
}

export const wsService = new WebSocketService();

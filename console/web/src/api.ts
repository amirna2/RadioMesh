import type { Hub, LiveEvent } from "./types";

const RECONNECT_MS = 2000;

export async function fetchHubs(): Promise<Hub[]> {
  const response = await fetch("/api/v1/hubs");
  if (!response.ok) {
    throw new Error(`GET /api/v1/hubs answered ${response.status}`);
  }
  return (await response.json()) as Hub[];
}

interface LiveHandlers {
  /** Called each time the connection opens, the first time included. */
  onOpen: () => void;
  onClose: () => void;
  onEvent: (event: LiveEvent) => void;
}

/**
 * Keeps a WebSocket to the console open, reconnecting every 2 s while it is down.
 * Returns a function that stops it.
 */
export function connectLive(handlers: LiveHandlers): () => void {
  let socket: WebSocket | undefined;
  let retry: number | undefined;
  let stopped = false;

  const open = () => {
    const scheme = location.protocol === "https:" ? "wss" : "ws";
    socket = new WebSocket(`${scheme}://${location.host}/api/v1/events`);
    socket.onopen = handlers.onOpen;
    socket.onmessage = (message) => {
      handlers.onEvent(JSON.parse(message.data as string) as LiveEvent);
    };
    socket.onclose = () => {
      if (stopped) return;
      handlers.onClose();
      retry = window.setTimeout(open, RECONNECT_MS);
    };
  };
  open();

  return () => {
    stopped = true;
    window.clearTimeout(retry);
    socket?.close();
  };
}

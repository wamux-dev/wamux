import { useEffect, useRef, useState } from 'react';
import useAuth from '@/hooks/useAuth';
import apiClient from '@/services/api/client';
import type { InstanceEvent } from '@/types/messages';

export type WsStatus = 'connecting' | 'open' | 'closed';

/** Pass as the instance to receive the events of every instance. */
export const ALL_INSTANCES = '*';

/**
 * Parses one /ws frame. The server sends `{ queue, payload }` where `payload`
 * is the event JSON serialized as a string.
 */
export function parseFrame(raw: string): InstanceEvent | null {
  try {
    const frame = JSON.parse(raw) as { queue?: unknown; payload?: unknown };
    const payload =
      typeof frame.payload === 'string' ? JSON.parse(frame.payload) : frame.payload;
    if (!payload || typeof payload !== 'object') return null;

    const event = payload as Record<string, unknown>;
    const data =
      event.data && typeof event.data === 'object'
        ? (event.data as Record<string, unknown>)
        : {};

    return {
      queue: typeof frame.queue === 'string' ? frame.queue : '',
      event: typeof event.event === 'string' ? event.event : '',
      data,
      raw: event,
    };
  } catch {
    return null;
  }
}

interface Subscriber {
  instanceId: string;
  onEvent: (event: InstanceEvent) => void;
  onStatus: (status: WsStatus) => void;
}

interface Connection {
  hub: Hub;
  scope: string;
  subscribers: Set<Subscriber>;
  ws: WebSocket | null;
  retryTimer: number | undefined;
  attempt: number;
  stopped: boolean;
  open: boolean;
}

interface Hub {
  key: string;
  apiUrl: string;
  apiKey: string;
  subscribers: Set<Subscriber>;
  connections: Map<string, Connection>;
}

/**
 * One hub per (apiUrl, apiKey), keyed by the ticket scope. Subscribers asking
 * for the same instance share a socket; while any subscriber wants every
 * instance, all of them share that single unfiltered socket instead of opening
 * a second one. Events from the all-instances socket are filtered by their
 * `instanceId` field before reaching instance-scoped subscribers.
 */
const hubs = new Map<string, Hub>();

function notifyStatus(conn: Connection, subscribers: Iterable<Subscriber> = conn.subscribers) {
  const status: WsStatus = conn.open ? 'open' : 'connecting';
  for (const subscriber of subscribers) subscriber.onStatus(status);
}

function closeConnection(conn: Connection) {
  conn.stopped = true;
  if (conn.retryTimer !== undefined) {
    window.clearTimeout(conn.retryTimer);
    conn.retryTimer = undefined;
  }
  const ws = conn.ws;
  conn.ws = null;
  conn.open = false;
  if (ws) {
    // Detach handlers before closing so cleanup does not schedule a retry that
    // outlives the connection.
    ws.onopen = null;
    ws.onmessage = null;
    ws.onclose = null;
    ws.onerror = null;
    ws.close();
  }
  conn.subscribers = new Set();
}

function retryConnection(conn: Connection) {
  if (conn.stopped) return;
  conn.attempt = Math.min(conn.attempt + 1, 6);
  if (conn.retryTimer !== undefined) window.clearTimeout(conn.retryTimer);
  conn.retryTimer = window.setTimeout(() => {
    conn.retryTimer = undefined;
    void connectConnection(conn);
  }, conn.attempt * 1000);
}

function eventInstanceId(event: InstanceEvent): string {
  const raw = event.raw as { instanceId?: unknown };
  return typeof raw.instanceId === 'string' ? raw.instanceId : '';
}

function dispatch(conn: Connection, event: InstanceEvent) {
  const sourceId = eventInstanceId(event);
  for (const subscriber of conn.subscribers) {
    if (conn.scope === ALL_INSTANCES) {
      if (subscriber.instanceId !== ALL_INSTANCES && subscriber.instanceId !== sourceId) {
        continue;
      }
    } else if (
      subscriber.instanceId !== ALL_INSTANCES &&
      subscriber.instanceId !== conn.scope
    ) {
      continue;
    }
    subscriber.onEvent(event);
  }
}

async function connectConnection(conn: Connection) {
  if (conn.stopped) return;

  let ticket: string;
  try {
    const response = await apiClient.post<{ ticket: string }>('/ws/ticket', null, {
      baseURL: conn.hub.apiUrl,
      headers: { apikey: conn.hub.apiKey },
    });
    ticket = response.data.ticket;
  } catch {
    if (!conn.stopped) retryConnection(conn);
    return;
  }
  if (conn.stopped) return;

  const scope =
    conn.scope === ALL_INSTANCES
      ? ''
      : `&instanceId=${encodeURIComponent(conn.scope)}`;
  const ws = new WebSocket(
    `${conn.hub.apiUrl.replace(/^http/, 'ws')}/ws?ticket=${encodeURIComponent(ticket)}${scope}`
  );
  conn.ws = ws;

  ws.onopen = () => {
    if (conn.stopped || conn.ws !== ws) return;
    conn.attempt = 0;
    conn.open = true;
    notifyStatus(conn);
  };

  ws.onmessage = (ev: MessageEvent<string>) => {
    if (conn.stopped || conn.ws !== ws) return;
    const parsed = parseFrame(ev.data);
    if (parsed) dispatch(conn, parsed);
  };

  ws.onclose = () => {
    if (conn.stopped || conn.ws !== ws) return;
    conn.ws = null;
    conn.open = false;
    notifyStatus(conn);
    retryConnection(conn);
  };

  ws.onerror = () => {
    // onclose fires next and schedules the retry.
    if (conn.ws === ws) ws.close();
  };
}

function createConnection(hub: Hub, scope: string): Connection {
  return {
    hub,
    scope,
    subscribers: new Set(),
    ws: null,
    retryTimer: undefined,
    attempt: 0,
    stopped: false,
    open: false,
  };
}

function reconcile(hub: Hub) {
  if (hub.subscribers.size === 0) {
    for (const conn of hub.connections.values()) closeConnection(conn);
    hub.connections.clear();
    hubs.delete(hub.key);
    return;
  }

  const hasAll = [...hub.subscribers].some((s) => s.instanceId === ALL_INSTANCES);
  const desired = new Map<string, Set<Subscriber>>();
  if (hasAll) {
    desired.set(ALL_INSTANCES, new Set(hub.subscribers));
  } else {
    for (const subscriber of hub.subscribers) {
      let set = desired.get(subscriber.instanceId);
      if (!set) {
        set = new Set();
        desired.set(subscriber.instanceId, set);
      }
      set.add(subscriber);
    }
  }

  for (const [scope, conn] of [...hub.connections]) {
    if (!desired.has(scope)) {
      closeConnection(conn);
      hub.connections.delete(scope);
    }
  }

  for (const [scope, subscribers] of desired) {
    let conn = hub.connections.get(scope);
    if (!conn) {
      conn = createConnection(hub, scope);
      conn.subscribers = new Set(subscribers);
      hub.connections.set(scope, conn);
      notifyStatus(conn);
      void connectConnection(conn);
    } else {
      const previous = conn.subscribers;
      conn.subscribers = new Set(subscribers);
      const added = [...subscribers].filter((s) => !previous.has(s));
      if (added.length > 0) notifyStatus(conn, added);
    }
  }
}

function subscribeHub(apiUrl: string, apiKey: string, subscriber: Subscriber): () => void {
  const key = `${apiUrl}|${apiKey}`;
  let hub = hubs.get(key);
  if (!hub) {
    hub = {
      key,
      apiUrl,
      apiKey,
      subscribers: new Set(),
      connections: new Map(),
    };
    hubs.set(key, hub);
  }
  hub.subscribers.add(subscriber);
  reconcile(hub);
  return () => {
    if (!hub || !hub.subscribers.delete(subscriber)) return;
    reconcile(hub);
  };
}

/**
 * Subscribes to one instance's events over /ws, or to all of them with
 * ALL_INSTANCES, and reports the connection status.
 *
 * The socket opens with a short-lived ticket, because a browser can only send
 * credentials in the URL and the global API key must not end up in proxy logs.
 * Each attempt gets a new ticket. It reconnects with a capped backoff. `onEvent` is held in a ref so a
 * changing callback never forces a reconnect. The returned status lets the UI
 * warn the operator when live updates are down.
 */
export default function useInstanceEvents(
  instanceId: string | undefined,
  onEvent: (event: InstanceEvent) => void
): WsStatus {
  const { apiUrl, apiKey } = useAuth();
  const handler = useRef(onEvent);
  // The only stored connection state is whether the socket for a given target
  // is open. Tagging it with the target key means a switch of instance/URL is
  // reported as "connecting" immediately, with no state written during the
  // effect body or its cleanup.
  const targetKey = `${apiUrl ?? ''}|${instanceId ?? ''}|${apiKey ?? ''}`;
  const [conn, setConn] = useState<{ key: string; status: WsStatus }>({
    key: '',
    status: 'closed',
  });

  // Keep the latest callback in the ref on every render so a changing callback
  // never forces the socket to reconnect.
  useEffect(() => {
    handler.current = onEvent;
  });

  const enabled = Boolean(instanceId && apiKey && apiUrl);

  useEffect(() => {
    if (!enabled || !instanceId || !apiKey || !apiUrl) return;
    const key = `${apiUrl}|${instanceId}|${apiKey}`;
    return subscribeHub(apiUrl, apiKey, {
      instanceId,
      onEvent: (event) => handler.current(event),
      onStatus: (status) =>
        setConn((previous) =>
          previous.key === key && previous.status === status
            ? previous
            : { key, status }
        ),
    });
  }, [apiUrl, apiKey, instanceId, enabled]);

  // No credentials to connect with: there is no socket, so the connection is
  // simply closed (and not a pending attempt).
  if (!enabled) return 'closed';
  // A connection record for a different target belongs to the previous socket;
  // this one is already "connecting".
  return conn.key === targetKey ? conn.status : 'connecting';
}

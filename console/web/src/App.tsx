import { useEffect, useState } from "react";
import { connectLive, fetchHubs } from "./api";
import type { Frame, Hub } from "./types";

const MAX_FRAMES = 100;

export function App() {
  const [hubs, setHubs] = useState<Record<string, Hub>>({});
  const [frames, setFrames] = useState<Frame[]>([]);
  const [live, setLive] = useState(false);
  const [loadError, setLoadError] = useState("");

  useEffect(() => {
    const loadHubs = () => {
      fetchHubs()
        .then((list) => {
          setHubs(Object.fromEntries(list.map((hub) => [hub.id, hub])));
          setLoadError("");
        })
        .catch((error: unknown) => {
          setLoadError(error instanceof Error ? error.message : String(error));
        });
    };
    return connectLive({
      // Fetch on every (re)connection: events sent while disconnected are gone.
      onOpen: () => {
        setLive(true);
        loadHubs();
      },
      onClose: () => setLive(false),
      onEvent: (event) => {
        if (event.type === "hub") {
          setHubs((current) => ({ ...current, [event.hub.id]: event.hub }));
        } else {
          setFrames((current) => [event.frame, ...current].slice(0, MAX_FRAMES));
        }
      },
    });
  }, []);

  const hubList = Object.values(hubs).sort((a, b) => a.id.localeCompare(b.id));

  return (
    <div className="page">
      <header className="masthead">
        <h1>RadioMesh Console</h1>
        <p className={live ? "link link-up" : "link link-down"} data-testid="live" role="status">
          {live ? "live" : "reconnecting"}
        </p>
      </header>

      <main>
        <section aria-labelledby="hubs-heading">
          <h2 id="hubs-heading">Hubs</h2>
          {loadError && (
            <p className="notice" role="alert">
              Could not load the hub list ({loadError}). It is fetched again when the connection
              returns.
            </p>
          )}
          {hubList.length === 0 ? (
            <p className="empty">
              No hub has connected yet. Point a hub at this computer's MQTT port and it appears
              here.
            </p>
          ) : (
            <ul className="hubs">
              {hubList.map((hub) => (
                <HubRow key={hub.id} hub={hub} />
              ))}
            </ul>
          )}
        </section>

        <section aria-labelledby="frames-heading">
          <h2 id="frames-heading">Frames</h2>
          <p className="caption">
            The last {MAX_FRAMES} frames received from the mesh, newest first.
          </p>
          <div className="table-scroll">
            <table className="frames">
              <thead>
                <tr>
                  <th scope="col">Arrived</th>
                  <th scope="col">Source</th>
                  <th scope="col">Topic</th>
                  <th scope="col" className="num">Counter</th>
                  <th scope="col" className="num">Hops</th>
                  <th scope="col">Signal</th>
                  <th scope="col" className="num">Bytes</th>
                  <th scope="col">Payload</th>
                </tr>
              </thead>
              <tbody data-testid="frames">
                {frames.map((frame) => (
                  <FrameRow key={frame.id} frame={frame} />
                ))}
              </tbody>
            </table>
          </div>
          {frames.length === 0 && (
            <p className="empty">No frames yet. They appear here as a hub receives them.</p>
          )}
        </section>
      </main>
    </div>
  );
}

function HubRow({ hub }: { hub: Hub }) {
  return (
    <li className={hub.online ? "hub hub-online" : "hub hub-offline"} data-testid={`hub-${hub.id}`}>
      <span className="hub-state">{hub.online ? "online" : "offline"}</span>
      <span className="hub-name">{hub.name || "Unnamed hub"}</span>
      <span className="hub-id id">{hub.id}</span>
      <dl className="hub-facts">
        <div>
          <dt>Address</dt>
          <dd>{hub.ip || "not reported"}</dd>
        </div>
        <div>
          <dt>Firmware</dt>
          <dd>{hub.fw || "not reported"}</dd>
        </div>
        {hub.wifiRssi !== undefined && (
          <div>
            <dt>Wi-Fi</dt>
            <dd>{hub.wifiRssi} dBm</dd>
          </div>
        )}
      </dl>
    </li>
  );
}

function FrameRow({ frame }: { frame: Frame }) {
  return (
    <tr data-testid="frame" data-src={frame.src} data-fc={frame.fc}>
      <td>{formatTime(frame.receivedAt)}</td>
      <td className="id">{frame.src}</td>
      <td className="id">{formatTopic(frame.topic)}</td>
      <td className="num">{frame.fc}</td>
      <td className="num">{frame.hops}</td>
      <td>
        <Signal rssi={frame.rssi} />
      </td>
      <td className="num">{frame.len}</td>
      <td className="id payload">{frame.data}</td>
    </tr>
  );
}

// LoRa receivers work from about -120 dBm (barely heard) up to about -40 dBm (next to it).
const RSSI_FLOOR = -120;
const RSSI_CEILING = -40;

function Signal({ rssi }: { rssi: number }) {
  const clamped = Math.min(RSSI_CEILING, Math.max(RSSI_FLOOR, rssi));
  const percent = ((clamped - RSSI_FLOOR) / (RSSI_CEILING - RSSI_FLOOR)) * 100;
  return (
    <span className="signal">
      <span className="signal-track" aria-hidden="true">
        <span className="signal-level" style={{ width: `${percent}%` }} />
      </span>
      <span className="signal-value">{rssi} dBm</span>
    </span>
  );
}

function formatTopic(topic: number): string {
  return `0x${topic.toString(16).toUpperCase().padStart(2, "0")}`;
}

function formatTime(iso: string): string {
  return new Date(iso).toLocaleTimeString([], { hour12: false });
}

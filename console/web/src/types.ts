// The shapes the console API returns (technical design, section 3.4).

export interface Hub {
  id: string;
  name: string;
  fw: string;
  ip: string;
  inclusion: string;
  online: boolean;
  contract: number;
  wifiRssi?: number;
  up: number;
  dropped: number;
  lastSeen: string;
}

export interface Frame {
  id: number;
  hub: string;
  src: string;
  dst: string;
  topic: number;
  devType: number;
  hops: number;
  lastHop: string;
  fc: number;
  rssi: number;
  snr: number;
  len: number;
  data: string;
  receivedAt: string;
}

export type LiveEvent =
  | { type: "hub"; hub: Hub }
  | { type: "frame"; frame: Frame };

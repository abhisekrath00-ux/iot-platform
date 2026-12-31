/** A connection the gateway's device explorer actually read, as reported by the agent.
 *  Only fields the read proved are present; anything absent was never established. */
export interface VerifiedConnection {
  transport: 'rtu' | 'tcp';
  port?: string;
  baud?: number;
  data_bits?: number;
  stop_bits?: number;
  parity?: string;
  host?: string;
  net_port?: number;
  unit: number;
  function: number;
  offset: number;
  count: number;
  words: number[];
  at?: string;
  verified_at?: string;
}

export interface Prefill {
  connection: Record<string, unknown>;
  probe: { port?: string; baud?: number; data_bits?: number; stop_bits?: number; parity?: string; address: number; func: number; register: number; count: number };
  note: string;
}

/** prefillFromVerified fills a device form from a verified read, and refuses rather than
 *  guessing: a connection whose transport does not match the chosen driver fills nothing. */
export function prefillFromVerified(v: VerifiedConnection, driver: string): Prefill | { error: string } {
  const wantsNet = driver === 'modbus-tcp';
  const isNet = v.transport === 'tcp';
  if (wantsNet !== isNet) {
    return {
      error: `The verified connection is ${isNet ? 'a TCP' : 'a serial RTU'} connection but the chosen profile reads ${wantsNet ? 'TCP' : 'serial'}. Nothing was filled; choose the matching profile or verify again.`,
    };
  }
  const when = v.verified_at ?? v.at;
  const stamp = when ? new Date(when).toLocaleString() : 'an unrecorded time';
  const where = isNet ? `${v.host}:${v.net_port}` : `${v.port} ${v.baud} baud ${v.data_bits}${(v.parity ?? '').charAt(0).toUpperCase()}${v.stop_bits}`;
  const connection = isNet
    ? { host: v.host, net_port: v.net_port, address: v.unit }
    : { port: v.port, baud: v.baud, data_bits: v.data_bits, stop_bits: v.stop_bits, parity: v.parity, address: v.unit };
  const probe = isNet
    ? { address: v.unit, func: v.function, register: v.offset, count: v.count }
    : { port: v.port, baud: v.baud, data_bits: v.data_bits, stop_bits: v.stop_bits, parity: v.parity, address: v.unit, func: v.function, register: v.offset, count: v.count };
  return {
    connection,
    probe,
    note: `Filled from a read that answered at ${stamp}: ${where}, unit ${v.unit}, registers ${v.offset}+${v.count}. Everything else is unchanged, and nothing here was guessed.`,
  };
}

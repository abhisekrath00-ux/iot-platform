import { VerifiedConnection } from './verifiedConnection';

/** A port test must never present a value as if the system knew it when it does not.
 *  reviewProbe splits the probe form into what a successful read on this gateway actually
 *  proved, what the person typed themselves, and what is still blank, so the wizard can say
 *  which is which and ask plainly for the rest instead of defaulting it. */

export type ProbeFieldKey = 'port' | 'baud' | 'data_bits' | 'stop_bits' | 'parity' | 'address' | 'func' | 'register' | 'count';
export type Provenance = 'proven' | 'unproven' | 'missing';

export interface ProbeValues {
  port?: string | number;
  baud?: string | number;
  data_bits?: string | number;
  stop_bits?: string | number;
  parity?: string;
  address?: string | number;
  func?: string | number;
  register?: string | number;
  count?: string | number;
}

export interface FieldReview { key: ProbeFieldKey; label: string; value: string; provenance: Provenance; }
export interface ProbeReview {
  fields: FieldReview[];
  provenAt: string | null;
  missing: string[];
  unproven: string[];
  proven: string[];
  canSend: boolean;
  headline: string;
}

const LABELS: Record<ProbeFieldKey, string> = {
  port: 'Port', baud: 'Baud', data_bits: 'Data bits', stop_bits: 'Stop bits',
  parity: 'Parity', address: 'Modbus address', func: 'Function', register: 'Register', count: 'Count',
};

const norm = (v: unknown): string => (v === undefined || v === null ? '' : String(v).trim().toLowerCase());

/** Fields the verified read can prove, in the order the form shows them. */
const ORDER: ProbeFieldKey[] = ['port', 'baud', 'data_bits', 'stop_bits', 'parity', 'address', 'func', 'register', 'count'];

function provenValue(v: VerifiedConnection | null, key: ProbeFieldKey): string {
  if (!v) return '';
  switch (key) {
    case 'port': return norm(v.transport === 'rtu' ? v.port : '');
    case 'baud': return norm(v.transport === 'rtu' ? v.baud : '');
    case 'data_bits': return norm(v.transport === 'rtu' ? v.data_bits : '');
    case 'stop_bits': return norm(v.transport === 'rtu' ? v.stop_bits : '');
    case 'parity': return norm(v.transport === 'rtu' ? v.parity : '');
    case 'address': return norm(v.unit);
    case 'func': return norm(v.function);
    case 'register': return norm(v.offset);
    case 'count': return norm(v.count);
  }
}

export function reviewProbe(values: ProbeValues, verified: VerifiedConnection | null, confirmedUnproven: boolean): ProbeReview {
  const v = verified && (verified.transport === 'rtu' || verified.transport === 'tcp') ? verified : null;
  const fields: FieldReview[] = ORDER.map(key => {
    const value = norm(values[key]);
    const proof = provenValue(v, key);
    const provenance: Provenance = value === '' ? 'missing' : proof !== '' && proof === value ? 'proven' : 'unproven';
    return { key, label: LABELS[key], value, provenance };
  });
  const missing = fields.filter(f => f.provenance === 'missing').map(f => f.label);
  const unproven = fields.filter(f => f.provenance === 'unproven').map(f => f.label);
  const proven = fields.filter(f => f.provenance === 'proven').map(f => f.label);
  const provenAt = v ? (v.verified_at ?? v.at ?? null) : null;
  const when = provenAt ? new Date(provenAt).toLocaleString() : 'an unrecorded time';
  let headline: string;
  if (!v) {
    headline = 'No read on this gateway has proven any of these settings. Enter what the meter label or manual states, then confirm them as your own values.';
  } else if (missing.length === 0 && unproven.length === 0) {
    headline = `Every setting here was proven by a read on this gateway at ${when}. Nothing was typed by hand.`;
  } else if (proven.length === 0) {
    headline = `A read on this gateway succeeded at ${when}, but none of the values below match it. Check them against the read before sending.`;
  } else {
    headline = `${proven.length} of ${fields.length} settings were proven by a read on this gateway at ${when}. The rest are your own values, not proof.`;
  }
  return { fields, provenAt, missing, unproven, proven, canSend: missing.length === 0 && (unproven.length === 0 || confirmedUnproven), headline };
}

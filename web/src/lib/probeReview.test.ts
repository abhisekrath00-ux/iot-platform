import { describe, expect, test } from 'vitest';
import { reviewProbe, ProbeValues } from './probeReview';
import { VerifiedConnection } from './verifiedConnection';

const verified: VerifiedConnection = {
  transport: 'rtu', port: 'COM7', baud: 9600, data_bits: 8, stop_bits: 1, parity: 'even',
  unit: 17, function: 3, offset: 3048, count: 2, words: [1, 2], verified_at: '2026-12-29T06:00:00Z',
};
const full: ProbeValues = { port: 'COM7', baud: 9600, data_bits: 8, stop_bits: 1, parity: 'even', address: 17, func: 3, register: 3048, count: 2 };

describe('reviewProbe', () => {
  test('a read that proved every value needs no confirmation', () => {
    const r = reviewProbe(full, verified, false);
    expect(r.proven).toHaveLength(9);
    expect(r.unproven).toEqual([]);
    expect(r.missing).toEqual([]);
    expect(r.canSend).toBe(true);
    expect(r.headline).toContain('proven by a read on this gateway');
  });

  test('with no verified read nothing is proven and an explicit confirmation is required', () => {
    const r = reviewProbe(full, null, false);
    expect(r.proven).toEqual([]);
    expect(r.unproven).toHaveLength(9);
    expect(r.canSend).toBe(false);
    expect(r.headline).toContain('No read on this gateway has proven any of these settings');
    expect(reviewProbe(full, null, true).canSend).toBe(true);
  });

  test('a blank field is missing, not a default, and blocks sending even when confirmed', () => {
    const r = reviewProbe({ ...full, port: '' }, verified, true);
    expect(r.missing).toEqual(['Port']);
    expect(r.canSend).toBe(false);
    expect(r.headline).toContain('8 of 9 settings were proven');
  });

  test('a typed value that contradicts the proven one is not proven', () => {
    const r = reviewProbe({ ...full, baud: 19200 }, verified, false);
    expect(r.fields.find(f => f.key === 'baud')!.provenance).toBe('unproven');
    expect(r.unproven).toEqual(['Baud']);
    expect(r.canSend).toBe(false);
    expect(r.headline).toContain('8 of 9 settings were proven');
  });

  test('a TCP read proves no serial setting', () => {
    const tcp: VerifiedConnection = { ...verified, transport: 'tcp', port: undefined, baud: undefined, data_bits: undefined, stop_bits: undefined, parity: undefined, host: '10.0.0.5', net_port: 502 };
    const r = reviewProbe(full, tcp, false);
    expect(r.fields.filter(f => f.provenance === 'proven').map(f => f.key)).toEqual(['address', 'func', 'register', 'count']);
    expect(r.canSend).toBe(false);
  });

  test('a malformed stored connection is treated as no proof at all', () => {
    const r = reviewProbe(full, { transport: 'nonsense' } as unknown as VerifiedConnection, false);
    expect(r.proven).toEqual([]);
    expect(r.canSend).toBe(false);
  });

  test('values are compared as text so form strings match numbers', () => {
    const r = reviewProbe({ ...full, baud: '9600', parity: 'EVEN' }, verified, false);
    expect(r.proven).toHaveLength(9);
    expect(r.canSend).toBe(true);
  });
});

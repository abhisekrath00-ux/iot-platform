import { describe, expect, it } from 'vitest';
import { prefillFromVerified } from './verifiedConnection';

const rtu = {
  transport: 'rtu' as const, port: 'COM7', baud: 9600, data_bits: 8, stop_bits: 1, parity: 'even',
  unit: 3, function: 3, offset: 0, count: 2, words: [1234, 567], at: '2026-12-29T09:00:00Z',
};
const tcp = {
  transport: 'tcp' as const, host: '10.1.2.3', net_port: 502,
  unit: 1, function: 4, offset: 10, count: 1, words: [7], at: '2026-12-29T09:00:00Z',
};

describe('prefillFromVerified', () => {
  it('carries exactly the proven serial fields and the proven register window', () => {
    const out = prefillFromVerified(rtu, 'modbus-generic');
    if ('error' in out) throw new Error(out.error);
    expect(out.connection).toEqual({ port: 'COM7', baud: 9600, data_bits: 8, stop_bits: 1, parity: 'even', address: 3 });
    expect(out.probe).toEqual({ port: 'COM7', baud: 9600, data_bits: 8, stop_bits: 1, parity: 'even', address: 3, func: 3, register: 0, count: 2 });
    expect(out.note).toContain('COM7 9600 baud 8E1');
    expect(out.note).toContain('nothing here was guessed');
  });

  it('carries a proven network connection without inventing serial fields', () => {
    const out = prefillFromVerified(tcp, 'modbus-tcp');
    if ('error' in out) throw new Error(out.error);
    expect(out.connection).toEqual({ host: '10.1.2.3', net_port: 502, address: 1 });
    expect(out.connection).not.toHaveProperty('baud');
    expect(out.probe).toEqual({ address: 1, func: 4, register: 10, count: 1 });
  });

  it('refuses when the transport does not match the chosen profile', () => {
    const out = prefillFromVerified(rtu, 'modbus-tcp');
    expect('error' in out && out.error).toMatch(/Nothing was filled/);
    const other = prefillFromVerified(tcp, 'modbus-generic');
    expect('error' in other && other.error).toMatch(/Nothing was filled/);
  });

  it('says plainly when the read has no recorded time', () => {
    const out = prefillFromVerified({ ...rtu, at: undefined }, 'modbus-generic');
    if ('error' in out) throw new Error(out.error);
    expect(out.note).toContain('unrecorded time');
  });
});

import EdgeDownloads from '../components/EdgeDownloads';
import { useEffect, useState } from 'react';
import { api } from '../lib/api';
import { DeviceInput, EDGE_TEMPLATES, deviceYaml, validateDevice } from '../lib/edgeSetup';

interface Site { id: string; name: string; }
interface Commissioning {server:string;tenant:string;transport_sha256:string;device_sha256:string;response_key_sha256:string}
interface Receipt {event_id:string;gateway_id:string;tenant_id:string;device_id:string;point_id:string;value:number;unit:string;quality:string;observed_at:string;received_at:string;state:string}
interface Minted { server_url: string; fallback_urls?: string[]; warnings?: string[]; gateway_id: string; claim_code: string; expires_at: string; enroll_string: string; retained_input?: Record<string,unknown>; state?: string; }
interface Gw { id: string; serial: string; status: string; kind: string; }

function save(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
  const a = document.createElement('a'); a.href = url; a.download = name; a.click(); URL.revokeObjectURL(url);
}

export default function EdgeSetup() {
  const [sites, setSites] = useState<Site[]>([]);
  const [site, setSite] = useState('');
  const [serial, setSerial] = useState('');
  const [dev, setDev] = useState<DeviceInput>({ deviceId: 'meter-1', templateId: EDGE_TEMPLATES[0].id, link: 'rtu', port: '', baud: undefined, parity: undefined, stopBits: 1, host: '', tcpPort: 502, address: 0, intervalSec: 10 });
  // Nothing about the link is known until the installer chooses it: the form starts blank and
  // reports what is still missing instead of opening with values it cannot prove.
  const [touched, setTouched] = useState(false);
  const set = (patch: Partial<DeviceInput>) => { setTouched(true); setDev((d) => ({ ...d, ...patch })); };
  const [minted, setMinted] = useState<Minted | null>(null);
  const [gw, setGw] = useState<Gw | null>(null);
  const [msg, setMsg] = useState('');
  const [busy, setBusy] = useState(false);
  const [commissioning, setCommissioning] = useState<Commissioning|null>(null);
  const [eventID,setEventID]=useState('');
  const [receipt,setReceipt]=useState<Receipt|null>(null);
  const [receiptError,setReceiptError]=useState('');
  const [commissioningMode,setCommissioningMode] = useState(false);
  useEffect(() => { api<Commissioning>('/v1/enrollment/commissioning').then(setCommissioning).catch(() => setCommissioning(null)); }, []);
  const errs = validateDevice(dev);
  const missing = [
    !dev.port && dev.link === 'rtu' ? 'port' : '',
    !dev.baud && dev.link === 'rtu' ? 'baud' : '',
    !dev.parity && dev.link === 'rtu' ? 'parity' : '',
    !(dev.address >= 1) ? 'Modbus address' : '',
  ].filter(Boolean) as string[];
  const tpl = EDGE_TEMPLATES.find((t) => t.id === dev.templateId)!;
  const [addr, setAddr] = useState<{ resolved: string[]; warnings: string[] } | null>(null);
  const api_url = minted?.server_url ?? addr?.resolved?.[0] ?? 'https://YOUR-SERVER-ADDRESS';
  const allAddr = minted ? [minted.server_url, ...(minted.fallback_urls ?? [])] : (addr?.resolved?.length ? addr.resolved : [api_url]);
  const warns = [...(minted?.warnings ?? addr?.warnings ?? [])];

  useEffect(() => { api<Site[]>('/v1/sites').then((s) => { setSites(s); if (s[0]) setSite(s[0].id); }).catch((e) => setMsg(String(e.message ?? e))); }, []);
  useEffect(() => { if (site) api<{ resolved: string[]; warnings: string[] }>(`/v1/system/endpoints?site=${encodeURIComponent(site)}`).then(setAddr).catch(() => setAddr(null)); }, [site]);
  useEffect(() => {
    if (!minted) return;
    const t = setInterval(() => api<Gw[]>('/v1/gateways').then((l) => setGw(l.find((g) => g.id === minted.gateway_id) ?? null)).catch(() => {}), 5000);
    return () => clearInterval(t);
  }, [minted]);

  async function mint() {
    setBusy(true); setMsg('');
    try { setMinted(await api<Minted>('/v1/enrollment/tokens', { method: 'POST', headers: commissioningMode ? {'X-HexThings-Commissioning':'1'} : {}, body: JSON.stringify({ site_id: site, serial: serial.trim(), ttl_hours: commissioningMode ? 1 : 72, kind: 'edge' }) })); }
    catch (e) { setMsg(String((e as Error).message ?? e)); }
    setBusy(false);
  }
  async function checkReceipt(){setReceipt(null);setReceiptError('');if(!minted)return;try{const r=await api<Receipt>(`/v1/enrollment/commissioning/receipt?gateway_id=${encodeURIComponent(minted.gateway_id)}&event_id=${encodeURIComponent(eventID.trim())}`);if(r.state!=='exact_event_received'||r.gateway_id!==minted.gateway_id||r.event_id!==eventID.trim()||r.tenant_id!==commissioning?.tenant)throw new Error('Exact receipt mismatch');setReceipt(r);}catch(e){setReceiptError(String((e as Error).message??e));}}
  const num = (k: keyof DeviceInput) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => set({ [k]: Number(e.target.value) });
  const lin = `sudo ./install.sh --server ${allAddr.join(',')} --code ${minted?.claim_code ?? 'CODE'} --serial ${serial || 'SERIAL'} --yes`;
  const win = `.\\install.ps1 -Server ${allAddr.join(',')} -Code ${minted?.claim_code ?? 'CODE'} -Serial ${serial || 'SERIAL'}`;
  const step = (n: number, t: string, done: boolean) => <span style={{ marginRight: 16, fontWeight: 600, opacity: done ? 1 : 0.6 }}>{done ? '✔' : n}. {t}</span>;

  return (
    <div>
      <h2>Set up an edge device</h2>
      <p className="muted">Describe the device, download its settings, install the edge agent on the box next to it, plug the sensor in. The platform then shows the data.</p>
      {!commissioningMode && <EdgeDownloads />}
      <div style={{ marginBottom: 12 }}>{step(1, 'Describe', !!serial && !errs.length)}{step(2, 'Get claim code', !!minted)}{step(3, commissioningMode ? 'Private handoff, not installation' : 'Install and connect', !commissioningMode && (gw?.status === 'active' || gw?.status === 'online'))}</div>

      <div className="card">
        <h3>1. Describe the edge device and sensor</h3>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill,minmax(220px,1fr))', gap: 10 }}>
          <label>Site<select value={site} onChange={(e) => setSite(e.target.value)}>{sites.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</select></label>
          <label>Edge box serial or name<input value={serial} onChange={(e) => setSerial(e.target.value)} placeholder="e.g. HX-PLANT1-01" /></label>
          <label>Sensor template<select value={dev.templateId} onChange={(e) => { const nt = EDGE_TEMPLATES.find((t) => t.id === e.target.value); set({ templateId: e.target.value, link: nt?.link ?? dev.link, provisionalConfirmed: false, unitsConfirmed: false, wordOrder: undefined, pduBase: undefined, readFunc: undefined, stopBits: nt?.stopBits ?? 1, ...(nt?.setupDefaults?{baud:nt.setupDefaults.baud,parity:nt.setupDefaults.parity,port:"",address:0}:{}) }); }}>{EDGE_TEMPLATES.map((t) => <option key={t.id} value={t.id}>{t.name}{t.provisional ? ' (provisional)' : ''}</option>)}</select></label>
          <label>Device id<input value={dev.deviceId} onChange={(e) => set({ deviceId: e.target.value })} /></label>
          <label>Connection<select value={dev.link} onChange={(e) => set({ link: e.target.value as 'rtu' | 'tcp' })}><option value="rtu">RS-485 serial (Modbus RTU)</option><option value="tcp">Network (Modbus TCP)</option></select></label>
          {dev.link === 'rtu' ? <>
            <label>Serial port<input value={dev.port} onChange={(e) => set({ port: e.target.value })} /></label>
            <label>Baud<select value={dev.baud ?? ''} onChange={num('baud')}><option value=''>Choose...</option>{[1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200].map((b) => <option key={b} value={b}>{b}</option>)}</select></label>
            <label>Parity<select value={dev.parity ?? ''} onChange={(e) => set({ parity: (e.target.value || undefined) as 'none' })}><option value=''>Choose...</option><option value='none'>none</option><option value='even'>even</option><option value='odd'>odd</option></select></label>
            <label>Stop bits<select value={dev.stopBits ?? 1} onChange={num('stopBits')}><option value={1}>1</option><option value={2}>2</option></select></label>
            {tpl.stopBits ? <p className="muted" style={{ fontSize: 12, margin: 0 }}>{tpl.stopBits} stop bits are vendor-documented for this device - preset from its manual. Check your exact model.</p> : null}
            {tpl.serial ? (() => {
              const s = tpl.serial!;
              const parts = [s.baud ? `${s.baud} baud` : '', s.parity ? `${s.parity} parity` : '', s.address !== undefined ? `unit ID ${s.address}` : ''].filter(Boolean).join(', ');
              const differs = (s.baud !== undefined && dev.baud !== s.baud) || (s.parity !== undefined && dev.parity !== s.parity) || (s.address !== undefined && dev.address !== s.address);
              return (
                <p className="muted" style={{ fontSize: 12, margin: 0, gridColumn: '1 / -1' }}>
                  This meter's factory serial settings: {parts}.
                  {differs ? <> The form keeps your current values. <button type="button" style={{ fontSize: 12, padding: '2px 8px', marginLeft: 4 }} onClick={() => set({ ...(s.baud !== undefined ? { baud: s.baud } : {}), ...(s.parity !== undefined ? { parity: s.parity } : {}), ...(s.address !== undefined ? { address: s.address } : {}) })}>Apply factory settings</button></> : ' The form matches them.'}
                </p>
              );
            })() : null}
          </> : <>
            <label>Host or IP<input value={dev.host} onChange={(e) => set({ host: e.target.value })} /></label>
            <label>TCP port<input type="number" value={dev.tcpPort} onChange={num('tcpPort')} /></label>
          </>}
          <label>Modbus address<input type="number" value={dev.address} onChange={num('address')} /></label>
          <label>Read every (s)<input type="number" value={dev.intervalSec} onChange={num('intervalSec')} /></label>
        </div>
        <p className="muted">{tpl.note}</p>
        {tpl.provisional && (
          <div className="muted" style={{ border: '1px solid var(--warn, #b58900)', padding: 8, borderRadius: 6 }}>
            <p style={{ margin: 0 }}><b>Provisional map.</b> {tpl.provisional}</p>
            <label style={{ display: 'flex', gap: 6, alignItems: 'center', marginTop: 8, width: '100%' }}>
              <input type="checkbox" style={{ width: 'auto' }} checked={!!dev.provisionalConfirmed} onChange={(e) => set({ provisionalConfirmed: e.target.checked })} />
              I have checked this against the meter or its manual
            </label>
            {tpl.unitsUnverified && (
              <label style={{ display: 'flex', gap: 6, alignItems: 'center', marginTop: 8, width: '100%' }}>
                <input type="checkbox" style={{ width: 'auto' }} checked={!!dev.unitsConfirmed} onChange={(e) => set({ unitsConfirmed: e.target.checked })} />
                I confirmed the meter reports the units shown for each point (unit registers, display or configuration tool)
              </label>
            )}
            {tpl.wordOrderUnverified && (
              <label style={{ display: 'block', marginTop: 8 }}>Word order (required - not documented by the vendor):
                <select style={{ display: 'block', width: '100%', marginTop: 4 }} value={dev.wordOrder ?? ''} onChange={(e) => set({ wordOrder: e.target.value || undefined })}>
                  <option value=''>Choose...</option><option value='abcd'>abcd</option><option value='badc'>badc</option><option value='cdab'>cdab</option><option value='dcba'>dcba</option>
                </select>
              </label>
            )}
            {tpl.pduBaseUnverified && (
              <label style={{ display: 'block', marginTop: 8 }}>Register base (required - not documented by the vendor):
                <select style={{ display: 'block', width: '100%', marginTop: 4 }} value={dev.pduBase ?? ''} onChange={(e) => set({ pduBase: (e.target.value || undefined) as 'listed' | 'minus1' | undefined })}>
                  <option value=''>Choose...</option><option value='listed'>Listed numbers as-is</option><option value='minus1'>Listed numbers minus 1</option>
                </select>
              </label>
            )}
            {tpl.funcUnverified && (
              <label style={{ display: 'block', marginTop: 8 }}>Read function (required - not documented by the vendor):
                <select style={{ display: 'block', width: '100%', marginTop: 4 }} value={dev.readFunc ?? ''} onChange={(e) => set({ readFunc: (e.target.value ? Number(e.target.value) : undefined) as 3 | 4 | undefined })}>
                  <option value=''>Choose...</option><option value={3}>FC 03 - read holding registers</option><option value={4}>FC 04 - read input registers</option>
                </select>
              </label>
            )}
          </div>
        )}
        <table><thead><tr><th>Point</th><th>Register</th><th>Unit</th><th>Valid range</th></tr></thead><tbody>
          {tpl.points.map((x) => <tr key={x.id}><td>{x.name??x.id}{x.description&&<small style={{display:"block"}}>{x.description}</small>}</td><td>{x.register}</td><td>{x.unit || '-'}</td><td>{x.min} to {x.max}</td></tr>)}
        </tbody></table>
        {!touched && missing.length > 0 && <p className="muted">Still to choose from your device or its documentation: {missing.join(', ')}. Nothing on this form has been read from the device.</p>}
        {touched && errs.map((e) => <p key={e} role="alert" style={{ color: '#dc2626' }}>{e}</p>)}
      </div>

      <div className="card" style={{ marginTop: 12 }}>
        <h3>2. Get the claim code and settings</h3>
        {commissioning && <label style={{display:"flex",gap:8,alignItems:"center"}}><input style={{width:"auto",margin:0}} type="checkbox" checked={commissioningMode} disabled={!!minted} onChange={e=>setCommissioningMode(e.target.checked)}/> Short commissioning handoff, no service installation</label>}
        {commissioningMode && <p>Confirm this server's independently trusted origin and fingerprints before importing a file. Server: {commissioning?.server}. Tenant: {commissioning?.tenant}. Claim 1 hour, result up to 45 minutes, certificate 1 day. No unattended deployment.</p>}
        {commissioningMode && <dl style={{overflowWrap:'anywhere'}}><dt>Transport PEM SHA256</dt><dd>{commissioning?.transport_sha256}</dd><dt>Device PEM SHA256</dt><dd>{commissioning?.device_sha256}</dd><dt>Result public key SHA256</dt><dd>{commissioning?.response_key_sha256}</dd></dl>}
        <button disabled={busy || !site || !serial.trim() || errs.length > 0 || !!minted} onClick={mint}>Create claim code</button>{' '}
        <details style={{ marginTop: 8 }}><summary>Advanced: download a settings file instead</summary>
          <p className="muted">The normal path needs no file. The guided setup at Gateway and data source setup pushes the source settings to the gateway and walks the port test and first reading; use this block only for a gateway you manage by hand or to troubleshoot.</p>
          <button className="secondary" disabled={errs.length > 0} onClick={() => save('edge-devices.yaml', deviceYaml(dev))}>Download device settings (YAML)</button>
        </details>
        {msg && <p role="alert">{msg}</p>}
        {minted && !commissioningMode && <p role="status">Claim code <code>{minted.claim_code}</code>, valid until {new Date(minted.expires_at).toLocaleString()}. It is shown once. Treat it like a password.</p>}
      </div>

      {commissioningMode ? <div className="card" style={{marginTop:12}}>
        <h3>3. Review the private commissioning handoff</h3>
        <p>Choose a private destination folder locally. This input is not an installation command. Keep it private for explicit same-key recovery; do not replay create after an uncertain result.</p>
        <button disabled={!minted?.retained_input} onClick={()=>save('hexthings-private-commissioning.json',JSON.stringify(minted?.retained_input,null,2))}>Download private input</button>
        <p>Linux only: run the unpacked adjacent manager as your non-root user with <code>./edge-manager.sh commissioning</code>, never sudo. Choose the private input, retained/prepared folders and separate accepted-identity destination, enter these independently authenticated fingerprints, then explicitly choose CREATE BOUND, RECOVER SAME, or separate ACCEPT PRIVATE. A 0644 browser download is refused. Make a private local copy first; other downloaded copies may remain. No Windows commissioning import or GUI is claimed.</p>
        <p role="status">{minted ? 'Claim minted. Identity, broker admission and first telemetry are not yet verified here.' : 'Waiting for one authenticated mint.'}</p>
        <p>After a lost reply, preserve the retained key/attempt and choose explicit recovery with the same private input. Expired or lost state needs an operator decision, not another gateway mint. Browser downloads may retain copies and cannot guarantee private permissions.</p>
        <h4>Read an exact server receipt</h4>
        <p>Enter the exact event ID independently observed by your test controller or operator. This is not automatic event discovery. Local retained identity does not prove runtime installation or telemetry. This read never promotes gateway status.</p>
        <label>Controller/operator-observed event ID<input value={eventID} onChange={e=>{setEventID(e.target.value);setReceipt(null);setReceiptError('');}}/></label>
        <button disabled={!minted||!eventID.trim()} onClick={()=>void checkReceipt()}>Check exact event receipt</button>
        {receiptError&&<p role="alert">Receipt unavailable: {receiptError}</p>}
        {receipt&&<p role="status" style={{overflowWrap:'anywhere'}}>Exact server event received: {receipt.event_id}. Gateway {receipt.gateway_id}. Tenant {receipt.tenant_id}. Device {receipt.device_id}, point {receipt.point_id}: {receipt.value} {receipt.unit}, {receipt.quality}. Observed {receipt.observed_at}, received {receipt.received_at}. Controller/operator-observed event ID, not product auto-discovery.</p>}
      </div> : <div className="card" style={{ marginTop: 12 }}>
        <h3>3. Install on the edge box, then plug in the sensor</h3>
        {warns.map((w) => <p key={w} role="alert" style={{ color: '#dc2626' }}>{w} Set it under Settings, Server addresses.</p>)}
        {minted?.fallback_urls?.length ? <p className="muted">Fallback addresses are included in the commands above (comma separated). The installer and the claim step try them in order if the first cannot be reached.</p> : null}
        <p>Use the installer download above. The commands below are an advanced path for unpacked archives, not required by the Windows setup application.</p>
        <p><b>Linux:</b></p><pre style={{ overflowX: 'auto' }}>{lin}</pre>
        <p><b>Windows (elevated PowerShell):</b></p><pre style={{ overflowX: 'auto' }}>{win}</pre>
        <p className="muted">Advanced path only: append the downloaded devices block to <code>/etc/hexmon/edge-agent.yaml</code>, run <code>edge-agent -check-config</code>, then start the service. The guided setup needs no file.</p>
        <p>{!minted ? 'Waiting for step 2.' : !gw ? 'Waiting for the edge box to check in…' : `Edge box ${gw.serial}: ${gw.status}.`}</p>
        <p className="muted">Honest status: the generated settings and install commands are unit-tested for format only. The full path (install, claim, meter read, data in the dashboard) has not been run on a real edge box or real meter. The platform never writes to the meter.</p>
      </div>}
    </div>
  );
}

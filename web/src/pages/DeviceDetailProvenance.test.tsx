// @vitest-environment jsdom
import {act} from 'react';
import {createRoot} from 'react-dom/client';
import {MemoryRouter,Route,Routes} from 'react-router-dom';
import {afterEach,expect,test,vi} from 'vitest';
import DeviceDetail from './DeviceDetail';
import {api} from '../lib/api';
vi.mock('../lib/api',()=>({api:vi.fn()}));
vi.mock('../components/DeviceTwin',()=>({default:()=>null}));
vi.mock('../components/ForecastCard',()=>({default:()=>null}));
vi.mock('../components/DeviceAttributes',()=>({default:()=>null}));
afterEach(()=>{vi.clearAllMocks();});

async function render(verified:unknown|Error){
 vi.mocked(api).mockImplementation((async(path: string)=>{
  if(path==='/v1/telemetry/latest')return [];
  if(path.endsWith('/health'))return {status:'ok'};
  if(path.startsWith('/v1/devices?q='))return [{id:'dev-1',name:'Main meter',profile:'modbus-generic',gateway_id:'gw-1',created_at:'2026-12-29T00:00:00Z'}];
  if(path.endsWith('/shadow'))return {reported:{},attributes:{}};
  if(path.startsWith('/v1/gateways/')){if(verified instanceof Error)throw verified;return verified;}
  return [];
 }) as never);
 const box=document.createElement('div'),root=createRoot(box);
 await act(async()=>root.render(<MemoryRouter initialEntries={['/devices/dev-1']}><Routes><Route path='/devices/:id' element={<DeviceDetail/>}/></Routes></MemoryRouter>));
 await act(async()=>{});
 return {box,root};
}

test('a gateway that reported a real read shows the connection as proven, without claiming calibration',async()=>{
 const {box,root}=await render({transport:'rtu',port:'COM7',baud:9600,data_bits:8,stop_bits:1,parity:'even',unit:17,function:3,offset:3048,count:2,words:[1,2],verified_at:'2026-12-29T06:00:00Z'});
 const card=box.querySelector('[aria-label="Connection provenance"]')!;
 expect(card.textContent).toContain('Proven by a read');
 expect(card.textContent).toContain('COM7');
 expect(card.textContent).toContain('unit 17');
 expect(card.textContent).toContain('does not prove the reading is calibrated');
 expect(card.textContent).not.toContain('Not proven.');
 await act(async()=>root.unmount());
});

test('no reported read leaves the connection plainly not proven',async()=>{
 const {box,root}=await render(new Error('404'));
 const card=box.querySelector('[aria-label="Connection provenance"]')!;
 expect(card.textContent).toContain('Not proven');
 expect(card.textContent).toContain('not proven');
 expect(card.textContent).not.toContain('Proven by a read');
 await act(async()=>root.unmount());
});

test('an unreadable stored connection is not treated as proof',async()=>{
 const {box,root}=await render({nonsense:true});
 const card=box.querySelector('[aria-label="Connection provenance"]')!;
 expect(card.textContent).toContain('Not proven');
 expect(card.textContent).toContain('cannot be read as a verified read');
 await act(async()=>root.unmount());
});

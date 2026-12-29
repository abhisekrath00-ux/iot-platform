// @vitest-environment jsdom
import {act} from 'react';
import {createRoot} from 'react-dom/client';
import {afterEach,expect,test,vi} from 'vitest';
import Onboarding from './Onboarding';
import {api} from '../lib/api';
vi.mock('../lib/api',()=>({api:vi.fn(),download:vi.fn(),EXTRA_DRIVERS:{},NETWORK_DRIVERS:[]}));
vi.mock('../components/EdgeDownloads',()=>({default:()=>null}));
vi.mock('../components/SiteSelect',()=>({SiteSelect:()=>null}));
afterEach(()=>{vi.clearAllMocks();window.history.replaceState(null,'','/onboarding');});

const probeConfig={port:'COM7',baud:9600,data_bits:8,stop_bits:1,parity:'even',address:17,func:3,register:3048,count:2,type:'f32',word_order:'cdab',timeout_ms:1500};
const verified={transport:'rtu',port:'COM7',baud:9600,data_bits:8,stop_bits:1,parity:'even',unit:17,function:3,offset:3048,count:2,words:[1,2],verified_at:'2026-12-29T06:00:00Z'};

async function render(connection:unknown){
 window.history.replaceState(null,'','/onboarding?session=session-999');
 vi.mocked(api).mockImplementation(async path=>{
  if(path==='/v1/sites'||path==='/v1/profiles')return [];
  if(path.endsWith('/verified-connection')){if(connection instanceof Error)throw connection;return connection;}
  return {session_id:'session-999',gateway_id:'gw-999',serial:'999',gateway_status:'active',device_id:'dev-1',state:'profiled',port_test:{config:probeConfig}};
 });
 const box=document.createElement('div'),root=createRoot(box);
 await act(async()=>root.render(<Onboarding/>));
 return {box,root};
}
const sendButton=(box:HTMLElement)=>Array.from(box.querySelectorAll<HTMLButtonElement>('button')).find(b=>b.textContent==='Send probe');

test('a probe whose values a real read proved can be sent without a second confirmation',async()=>{
 const {box,root}=await render(verified);
 expect(box.textContent).toContain('Every setting here was proven by a read on this gateway');
 expect(box.textContent).toContain('Port: proven');
 const review=Array.from(box.querySelectorAll('label')).find(l=>l.textContent?.includes('I reviewed the probe settings'))?.querySelector('input') as HTMLInputElement;
 expect(sendButton(box)?.disabled).toBe(true);
 await act(async()=>review.click());
 expect(sendButton(box)?.disabled).toBe(false);
 expect(box.textContent).not.toContain('No read on this gateway has proven them');
 await act(async()=>root.unmount());
});

test('typed values with no read are not sendable until the person confirms they are their own',async()=>{
 const {box,root}=await render(new Error('404'));
 expect(box.textContent).toContain('No read on this gateway has proven any of these settings');
 expect(sendButton(box)?.disabled).toBe(true);
 const confirm=Array.from(box.querySelectorAll('label')).find(l=>l.textContent?.includes('No read on this gateway has proven them'))?.querySelector('input') as HTMLInputElement;
 const review=Array.from(box.querySelectorAll('label')).find(l=>l.textContent?.includes('I reviewed the probe settings'))?.querySelector('input') as HTMLInputElement;
 expect(confirm).toBeTruthy();
 await act(async()=>confirm.click());
 expect(sendButton(box)?.disabled).toBe(true);
 await act(async()=>review.click());
 expect(sendButton(box)?.disabled).toBe(false);
 await act(async()=>root.unmount());
});

test('a read that proved a different port leaves that field unproven and says so',async()=>{
 const {box,root}=await render({...verified,port:'COM9'});
 expect(box.textContent).toContain('Port: your value, not proven');
 expect(box.textContent).toContain('settings were proven by a read on this gateway');
 expect(sendButton(box)?.disabled).toBe(true);
 await act(async()=>root.unmount());
});

test('an unreadable stored connection proves nothing rather than crashing the step',async()=>{
 const {box,root}=await render({nonsense:true});
 expect(box.textContent).toContain('cannot be read as a verified read');
 expect(sendButton(box)?.disabled).toBe(true);
 await act(async()=>root.unmount());
});

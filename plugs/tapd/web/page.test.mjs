import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
const script=fs.readFileSync(new URL('./page.js',import.meta.url),'utf8');
function page(keys=[],restartRequired=false,rpcOverride=null,storage=new Map()){
 const nodes=new Map(), created=[];
 const localStorage={getItem:key=>storage.has(key)?storage.get(key):null,setItem:(key,value)=>storage.set(key,String(value)),removeItem:key=>storage.delete(key)};
 const get=id=>{if(!nodes.has(id)) nodes.set(id,{id,value:'',textContent:'',hidden:id==='status-menu',disabled:false,required:false,open:false,firstChild:null,children:[],listeners:{},attributes:{},addEventListener(n,f){this.listeners[n]=f},setAttribute(n,v){this.attributes[n]=v},append(child){if(!this.firstChild)this.firstChild=child;this.children.push(child)},reportValidity(){return true},showModal(){this.shownModal=true},close(){this.closed=true}}); return nodes.get(id)};
 const calls=[];
 const bridge={status:async()=>({keys}),save:async values=>{calls.push(['save',{...values}]); return {keys:['TAPD_ACCESS_TOKEN'],restartRequired}}};
 const defaultRpc=async(method,args)=>{if(method==='tapd.projects')return {projects:[{id:'123',name:'演示项目'}]};if(method==='tapd.item')return {type:'story',title:'标题',status:'developing',priority:'高',owner:'alice',description:'第一段\n第二段',descriptionHtml:'<p>第一段</p><table><tr><td>格子</td></tr></table>',workspaceId:'123',workspaceName:'演示项目',attachments:[{id:'a1',filename:'规格.pdf',contentType:'application/pdf',owner:'alice',created:'2026-12-07'}]};
 if(method==='tapd.attachment_url')return {url:'https://file.tapd.cn/tmp/x',filename:'规格.pdf'};return {items:[{type:'story',id:'999',title:'需求标题',status:'developing',statusLabel:'开发中',priority:'高',owner:'alice',workspaceId:'123',workspaceName:'演示项目',summary:'摘要'}],workspaceId:'123',workspaceName:'演示项目',hasMore:false}};
 const rpc=async(method,args)=>{calls.push([method,args]);return (rpcOverride||defaultRpc)(method,args)};
 const download=async(url,filename)=>{calls.push(['download',{url,filename}]);return 'D:\\下载\\'+filename};
 const openBrowser=async(url)=>{calls.push(['openBrowser',{url}]);return {id:'tab-1'}};
 const context={document:{listeners:{},addEventListener(name,fn){this.listeners[name]=fn},getElementById:get,createElement(tag){const el={tag,className:'',textContent:'',value:'',children:[],listeners:{},attributes:{},append(child){this.children.push(child)},addEventListener(name,fn){this.listeners[name]=fn},setAttribute(name,value){this.attributes[name]=value},getAttribute(name){return this.attributes[name]}};created.push(el);return el}},window:{reasonix:{secrets:bridge,rpc,download,openBrowser},localStorage}};
 vm.runInNewContext(script,context); return {get,calls,created,document:context.document};
}
const flush=()=>new Promise(resolve=>setImmediate(resolve));
function applyStatus(p){const menu=p.get('status-menu');const foot=menu.children.find(n=>n.className==='multiselect-foot');const btn=foot.children.find(c=>c.className.includes('multiselect-apply'));btn.listeners.click();}
test('settings dialog opens only on click and filter bar always exists',async()=>{
 const p=page();await flush();
 assert.notEqual(p.get('config').open,true);
 assert.equal(p.get('meta').textContent.includes('设置'),true);
 p.get('help').listeners.click();assert.equal(p.get('config').shownModal,true);
 assert.ok(p.get('project')&&p.get('status-filter')&&p.get('priority-filter'));
});
test('a configured token loads projects before work and sends empty filters',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 assert.deepEqual(p.calls.map(c=>c[0]),['tapd.projects','tapd.work']);
 assert.equal(JSON.stringify(p.calls[1][1]),JSON.stringify({page:1,limit:30,workspaceId:'',status:'',priorityLabel:''}));
 assert.ok(p.created.every(n=>n.className!=='story-id'));
});
test('changing a filter reloads work with that filter',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 const menu=p.get('status-menu');
 const box=menu.children.flatMap(n=>n.children).find(c=>c.type==='checkbox'&&c.value==='developing');
 box.checked=true;box.listeners.change();
 applyStatus(p);
 p.get('priority-filter').value='高';p.get('priority-filter').listeners.change();await flush();
 const work=p.calls.filter(c=>c[0]==='tapd.work');
 const last=work[work.length-1][1];
 assert.equal(last.status,'developing');assert.equal(last.priorityLabel,'高');
});
test('status filter accepts more than one selection',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false,async()=>({items:[
  {type:'story',id:'1',title:'甲',status:'status_5',statusLabel:'待评审'},
  {type:'story',id:'2',title:'乙',status:'developing',statusLabel:'开发中'}
 ],hasMore:false}));
 await flush();
 const boxes=p.get('status-menu').children.flatMap(n=>n.children).filter(c=>c.type==='checkbox');
 for(const value of ['status_5','developing']){
  const box=boxes.find(c=>c.value===value);box.checked=true;box.listeners.change();await flush();
 }
 applyStatus(p);await flush();
 const work=p.calls.filter(c=>c[0]==='tapd.work');
 assert.equal(work[work.length-1][1].status,'status_5|developing');
 assert.equal(p.get('status-toggle').textContent,'待评审、开发中');
});
test('status menu stays a draft until 确定 is clicked',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 const before=p.calls.filter(c=>c[0]==='tapd.work').length;
 const box=p.get('status-menu').children.flatMap(n=>n.children).find(c=>c.type==='checkbox'&&c.value==='developing');
 box.checked=true;box.listeners.change();await flush();
 assert.equal(p.calls.filter(c=>c[0]==='tapd.work').length,before);
 assert.equal(p.get('status-toggle').textContent,'全部状态');
 applyStatus(p);await flush();
 const work=p.calls.filter(c=>c[0]==='tapd.work');
 assert.equal(work.length,before+1);
 assert.equal(work[work.length-1][1].status,'developing');
 assert.equal(p.get('status-toggle').textContent,'开发中');
 assert.equal(p.get('status-menu').hidden,true);
});
test('status menu closes when clicking outside and its options keep a flex layout',async()=>{
 const css=fs.readFileSync(new URL('./page.css',import.meta.url),'utf8');
 assert.ok(css.includes('.filters > label'));
 assert.ok(css.includes('.multiselect-option { display: flex'));
 assert.ok(css.includes('.multiselect-option input { flex: 0 0 auto'));
 assert.ok(css.includes('min-width: 240px'));
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 p.get('status-toggle').listeners.click();
 assert.equal(p.get('status-menu').hidden,false);
 p.document.listeners.click({target:{closest:()=>p.get('status-filter')}});
 assert.equal(p.get('status-menu').hidden,false);
 p.document.listeners.click({target:{closest:()=>null}});
 assert.equal(p.get('status-menu').hidden,true);
 assert.equal(p.get('status-toggle').attributes['aria-expanded'],'false');
});
test('different status labels always receive different card tones',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false,async()=>({items:[
  {type:'story',id:'1',title:'甲',status:'status_5',statusLabel:'制作中'},
  {type:'story',id:'2',title:'乙',status:'status_11',statusLabel:'规划中'},
  {type:'story',id:'3',title:'丙',status:'status_4',statusLabel:'已完成'}
 ],hasMore:false}));
 await flush();
 const tones=p.created.filter(n=>typeof n.className==='string'&&/^badge tone-/.test(n.className));
 assert.equal(tones.length,3);
 assert.equal(new Set(tones.map(n=>n.className)).size,3);
});
test('priority badges follow the requested color order',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false,async()=>({items:[
  {type:'story',id:'1',title:'甲',status:'planning',priority:'1'},
  {type:'story',id:'2',title:'乙',status:'planning',priority:'8'}
 ],hasMore:false}));
 await flush();
 const cards=p.created.filter(n=>n.className==='story');
 const first=cards[0].children[0].children.filter(n=>n.className.startsWith('badge'));
 const second=cards[1].children[0].children.filter(n=>n.className.startsWith('badge'));
 assert.equal(first[0].textContent,'需求');
 assert.equal(first[1].textContent,'1');
 assert.match(first[1].className,/priority-8/);
 assert.match(second[1].className,/priority-1/);
});
test('detail keeps paragraphs and shows attachments',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 const card=p.created.find(n=>n.className==='story');
 await card.listeners.click();await flush();
 assert.match(p.get('detail-body').innerHTML,/第一段/);
 assert.match(p.get('detail-body').innerHTML,/格子/);
 assert.equal(p.get('detail-attachments').hidden,false);
 assert.equal(p.get('attachment-list').children.length,1);
 assert.equal(p.get('detail-title').textContent.includes('#'),false);
});
test('a saved token is used immediately when the host declares no restart',async()=>{
 const p=page([],false);await flush();
 p.get('token').value='sentinel';await p.get('config-form').listeners.submit({preventDefault(){}});
 assert.deepEqual(p.calls.map(c=>c[0]),['save','tapd.projects','tapd.work']);
 assert.equal(p.get('config').closed,true);
 assert.doesNotMatch(p.get('config-status').textContent,/重启/);
});
test('a full-screen overlay covers pending data requests and hides when they finish',async()=>{
 let release;const gate=new Promise(resolve=>{release=resolve});
 const p=page(['TAPD_ACCESS_TOKEN'],false,async(method)=>{
  if(method==='tapd.projects')return {projects:[]};
  if(method==='tapd.work'){await gate;return {items:[],hasMore:false}}
 });
 await flush();
 assert.equal(p.get('loading').hidden,false);
 release();await flush();
 assert.equal(p.get('loading').hidden,true);
});
test('custom status codes show labels and distinct card tones',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false,async()=>({items:[
  {type:'story',id:'1',title:'甲',status:'status_5',statusLabel:'待评审'},
  {type:'bug',id:'2',title:'乙',status:'status_4'},
  {type:'task',id:'3',title:'丙',status:'developing',statusLabel:'开发中'}
 ],hasMore:false}));
 await flush();
 const badges=p.created.filter(n=>typeof n.className==='string'&&n.className.startsWith('badge tone-'));
 assert.ok(badges.some(n=>n.textContent==='待评审'));
 assert.ok(badges.some(n=>n.textContent==='状态 4'));
 assert.ok(!p.created.some(n=>n.textContent==='status_5'));
 assert.ok(badges.every(n=>/^badge tone-(10|[1-9])$/.test(n.className)));
 assert.ok(new Set(badges.map(n=>n.className)).size>=2);
 const menu=p.get('status-menu');
 assert.ok(menu.children.some(n=>n.children.some(c=>c.type==='checkbox'&&c.value==='status_5')));
});
test('clicking anywhere on the card opens the matching work item',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 const card=p.created.find(n=>n.className==='story');
 const title=p.created.find(n=>n.className==='story-title');
 assert.equal(card.attributes.role,'button');
 assert.equal(card.attributes.tabindex,'0');
 assert.equal(Object.keys(title.listeners).length,0);
 await card.listeners.click();await flush();
 assert.equal(p.calls.filter(c=>c[0]==='tapd.item').length,1);
 assert.equal(p.get('detail').hidden,false);
});
test('detail keeps rich markup and renders attachment cards with download',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 const card=p.created.find(n=>n.className==='story');await card.listeners.click();await flush();
 assert.equal(p.get('detail-body').innerHTML,'<p>第一段</p><table><tr><td>格子</td></tr></table>');
 const attachment=p.get('attachment-list').children[0];
 const name=attachment.children.find(n=>n.className==='attachment-name');
 const meta=attachment.children.find(n=>n.className==='attachment-meta');
 const button=meta.children.find(n=>n.className==='attachment-download');
 assert.equal(name.textContent,'规格.pdf');
 assert.ok(meta.textContent.includes('alice'));
 await button.listeners.click();await flush();
 assert.equal(p.calls.filter(c=>c[0]==='tapd.attachment_url').length,1);
 assert.equal(p.calls.filter(c=>c[0]==='download').length,1);
});
test('detail header closes with an SVG X and shows status plus priority',async()=>{
 const html=fs.readFileSync(new URL('./index.html',import.meta.url),'utf8');
 assert.ok(html.includes('<svg'));
 assert.equal(html.includes('返回列表'),false);
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 const card=p.created.find(n=>n.className==='story');await card.listeners.click();await flush();
 const badges=p.get('detail-badges').children.map(n=>n.textContent);
 assert.ok(badges.includes('高'));
 assert.ok(badges.includes('开发中'));
});
test('filters are saved and restored by a page opened later',async()=>{
 const storage=new Map();
 const p=page(['TAPD_ACCESS_TOKEN'],false,null,storage);await flush();
 p.get('project').value='123';p.get('project').listeners.change();await flush();
 const box=p.get('status-menu').children.flatMap(n=>n.children).find(c=>c.type==='checkbox'&&c.value==='developing');
 box.checked=true;box.listeners.change();
 applyStatus(p);
 p.get('priority-filter').value='高';p.get('priority-filter').listeners.change();await flush();
 assert.deepEqual(JSON.parse(storage.get('reasonix.tapd.filters.v1')),{workspaceId:'123',statuses:['developing'],priorityLabel:'高'});
 const q=page(['TAPD_ACCESS_TOKEN'],false,null,storage);await flush();
 const work=q.calls.filter(c=>c[0]==='tapd.work')[0][1];
 assert.equal(work.workspaceId,'123');
 assert.equal(work.status,'developing');
 assert.equal(work.priorityLabel,'高');
 assert.equal(q.get('status-toggle').textContent,'开发中');
});
test('card meta no longer repeats project, owner or priority',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false);await flush();
 const meta=p.created.find(n=>n.className==='story-meta');
 assert.doesNotMatch(meta.textContent,/项目|处理人|优先级/);
});
test('links in the work detail open in the built-in browser',async()=>{
 const p=page(['TAPD_ACCESS_TOKEN'],false,async(method)=>{
  if(method==='tapd.projects')return {projects:[]};
  if(method==='tapd.item')return {type:'story',title:'标题',status:'developing',priority:'高',description:'说明',descriptionHtml:'<p><a href="https://www.tapd.cn/123">需求</a></p>',attachments:[]};
  return {items:[{type:'story',id:'1',title:'标题',status:'developing',statusLabel:'开发中'}],hasMore:false};
 });
 await flush();
 const card=p.created.find(n=>n.className==='story');await card.listeners.click();await flush();
 let prevented=false;
 p.get('detail-body').listeners.click({preventDefault(){prevented=true},target:{closest:()=>({getAttribute:()=> 'https://www.tapd.cn/123'})}});
 assert.equal(prevented,true);
 assert.deepEqual(p.calls.find(c=>c[0]==='openBrowser')[1],{url:'https://www.tapd.cn/123'});
});
test('status and priority palettes are reversed but stay defined',async()=>{
 const css=fs.readFileSync(new URL('./page.css',import.meta.url),'utf8');
 const tone=css.indexOf('--tone-1:'), toneEnd=css.indexOf('--tone-10:',tone);
 const priority=css.indexOf('--priority-1:'), priorityEnd=css.indexOf('--priority-8:',priority);
 assert.ok(tone>=0&&toneEnd>tone);
 assert.ok(priority>=0&&priorityEnd>priority);
 assert.match(css.slice(tone,toneEnd+80),/--tone-1:\s*#9d174d/);
 assert.match(css.slice(tone,toneEnd+80),/--tone-10:\s*#b7791f/);
 assert.match(css.slice(priority,priorityEnd+80),/--priority-1:\s*#c05621/);
 assert.match(css.slice(priority,priorityEnd+80),/--priority-8:\s*#6b7280/);
 assert.ok(css.includes('.badge.priority-1, .badge.priority-2'));
});

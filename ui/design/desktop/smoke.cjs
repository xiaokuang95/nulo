#!/usr/bin/env node
// UI-design-only checks. Fresh profile, loopback assets, synthetic fixtures; no SDK/native/OS operations.
// Run only after sources are frozen: node ui/design/desktop/smoke.cjs --screenshots .tmp-shots/design-codex-current
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const http = require('node:http');
const crypto = require('node:crypto');
const { spawn } = require('node:child_process');
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const root = __dirname;
const screenshotIndex = process.argv.indexOf('--screenshots');
assert(screenshotIndex < 0 || (process.argv[screenshotIndex + 1] && !process.argv[screenshotIndex + 1].startsWith('--')), '--screenshots requires a directory');
const output = screenshotIndex < 0 ? null : path.resolve(process.argv[screenshotIndex + 1]);
const browserPath = [process.env.BROWSER, 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe', 'C:/Program Files/Google/Chrome/Application/chrome.exe', '/usr/bin/chromium', '/usr/bin/google-chrome'].find((p) => p && fs.existsSync(p));
const mime = { '.html':'text/html; charset=utf-8', '.js':'text/javascript; charset=utf-8', '.css':'text/css; charset=utf-8', '.png':'image/png' };
function inventory(directory = root, prefix = '') {
  return fs.readdirSync(directory, {withFileTypes:true}).flatMap((entry) => {
    const name = prefix + entry.name;
    if (entry.isDirectory() && (name === 'assets' || name.startsWith('assets/'))) return inventory(path.join(directory,entry.name),name+'/');
    return entry.isFile() && (name.startsWith('assets/') || /\.(html|css|[cm]?js)$/.test(name)) ? [name] : [];
  }).sort();
}
const sha256 = (buffer) => crypto.createHash('sha256').update(buffer).digest('hex');
const hashes = () => Object.fromEntries(inventory().map((name) => [name,sha256(fs.readFileSync(path.join(root,name)))]));
const sourceHashes = hashes();
const assets = new Map(Object.keys(sourceHashes).map((name) => [name,fs.readFileSync(path.join(root,name))]));
const result = {
  status:'running', scope:'Local UI design regression evidence only. No complete 1:1, native, SDK, service or unseen-state acceptance.',
  source_sha256:sourceHashes, runner_sha256:sha256(fs.readFileSync(__filename)),
  checks:[], captures:[], capture_geometry:[], errors:[], external_requests:[], missing_assets:[],
};
const profile = fs.mkdtempSync(path.join(os.tmpdir(),'codex-ui-design-'));
let browser, socket, server, url, serial = 0, fixtureSequence = 0, browserStderr = '', viewport = {width:1280,height:820};
const pending = new Map();
async function until(fn,label,timeout = 7000) {
  const deadline = Date.now()+timeout;
  let last;
  do { try { const value = await fn(); if(value) return value; } catch(error) {last=error;} await sleep(50); } while(Date.now()<deadline);
  throw new Error(`Timed out: ${label}${last ? ` (${last.message})` : ''}`);
}
function cdp(method,params = {}) {
  const id = ++serial;
  return new Promise((resolve,reject) => {
    const timeout = setTimeout(() => {pending.delete(id);reject(new Error(`CDP timeout: ${method}`));},10000);
    pending.set(id,{resolve,reject,timeout});socket.send(JSON.stringify({id,method,params}));
  });
}
async function evaluate(expression) {
  const value = await cdp('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});
  if(value.exceptionDetails) throw new Error(value.exceptionDetails.exception?.description || value.exceptionDetails.text);
  return value.result.value;
}
const element = (selector) => `document.querySelector(${JSON.stringify(selector)})`;
const visible = (selector) => evaluate(`(() => {const el=${element(selector)};if(!el || el.closest('[hidden]')) return false;const r=el.getBoundingClientRect();return r.width>0 && r.height>0 && getComputedStyle(el).visibility!=='hidden';})()`);
async function pointClick(x,y) {
  await cdp('Input.dispatchMouseEvent',{type:'mousePressed',button:'left',clickCount:1,x,y});
  await cdp('Input.dispatchMouseEvent',{type:'mouseReleased',button:'left',clickCount:1,x,y});
}
async function click(selector) {
  const point = await evaluate(`(() => {const el=${element(selector)};if(!el || el.closest('[hidden]') || el.disabled) throw Error('Not interactive: '+${JSON.stringify(selector)});const target=el.matches('input[type="checkbox"]') && el.closest('label') ? el.closest('label') : el;target.scrollIntoView({block:'nearest'});const r=target.getBoundingClientRect();if(!r.width || !r.height) throw Error('Zero size: '+${JSON.stringify(selector)});const x=r.x+r.width/2,y=r.y+r.height/2;const hit=document.elementFromPoint(x,y);if(!target.contains(hit)) throw Error('Obscured: '+${JSON.stringify(selector)});return {x,y};})()`);
  await pointClick(point.x,point.y);
}
async function focus(selector) {await evaluate(`${element(selector)}.focus({preventScroll:true})`);}
async function type(selector,value) {
  await click(selector);
  await evaluate(`(() => {const el=${element(selector)};el.value=${JSON.stringify(value)};el.dispatchEvent(new Event('input',{bubbles:true}));})()`);
}
async function change(selector,value) {
  await evaluate(`(() => {const el=${element(selector)};if(!el || el.disabled) throw Error('Missing or disabled change target');el.value=${JSON.stringify(String(value))};el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));})()`);
}
async function key(key,modifiers = 0,code = key) {
  const codes={Enter:13,Escape:27,Tab:9,ArrowDown:40,ArrowUp:38,ArrowRight:39,ArrowLeft:37,Home:36,End:35,Backspace:8,Delete:46,' ':32};
  const windowsVirtualKeyCode=codes[key] || key.toUpperCase().charCodeAt(0);
  await cdp('Input.dispatchKeyEvent',{type:'keyDown',key,code,modifiers,windowsVirtualKeyCode,...(key==='Enter'?{text:'\r'}:{})});
  await cdp('Input.dispatchKeyEvent',{type:'keyUp',key,code,modifiers,windowsVirtualKeyCode});
}
async function route(name) {await until(() => evaluate(`document.querySelector('#app').dataset.route===${JSON.stringify(name)}`),`route ${name}`);}
async function check(expression,label) {assert(await evaluate(expression),label);result.checks.push(label);console.log(`PASS ${label}`);}
async function load(suffix = '/') {
  const expected=new URL(url+suffix);
  // A changed hash alone is same-document navigation; each fixture needs fresh in-memory state.
  expected.searchParams.set('__smoke',String(++fixtureSequence));
  await cdp('Page.navigate',{url:expected.href});
  await until(() => evaluate(`document.readyState==='complete' && !!document.querySelector('#browserWorkspace') && location.pathname+location.search===${JSON.stringify(expected.pathname+expected.search)} && ${expected.hash ? `location.hash===${JSON.stringify(expected.hash)}` : 'true'}`),'fresh fixture '+suffix);
}
async function dimensions(width,height) {
  viewport={width,height};
  await cdp('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile:false});await sleep(100);
  await check('document.documentElement.scrollWidth<=innerWidth',`no document overflow at ${width}x${height}`);
}
async function snapshot(name,clip,subject) {
  const missingSymbols=await evaluate(`[...document.querySelectorAll('use')].map(use=>use.getAttribute('href')).filter(href=>href?.startsWith('#') && !document.getElementById(href.slice(1)))`);
  assert.deepEqual([...new Set(missingSymbols)],[],name+': all SVG icon references resolve');
  if(!output) return;
  fs.mkdirSync(output,{recursive:true});
  await cdp('Input.dispatchMouseEvent',{type:'mouseMoved',x:viewport.width-2,y:viewport.height-2});
  await evaluate(`Promise.all([...document.images].map(img=>img.decode().catch(()=>{})))`);
  await sleep(50);
  const geometry=await evaluate(`({route:document.querySelector('#app').dataset.route,hash:location.hash,settingsScroll:document.querySelector('#settingsContent').scrollTop,subject:${subject ? `(() => {const r=${element(subject)}.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height};})()` : 'null'}})`);
  const image=await cdp('Page.captureScreenshot',{format:'png',captureBeyondViewport:false,...(clip?{clip:{...clip,scale:1}}:{})});
  const data=Buffer.from(image.data,'base64');
  const png={width:data.readUInt32BE(16),height:data.readUInt32BE(20)};
  if(clip) {assert.equal(png.width,clip.width,`${name}: captured width`);assert.equal(png.height,clip.height,`${name}: captured height`);}
  fs.writeFileSync(path.join(output,name+'.png'),data);
  result.captures.push(name+'.png');
  result.capture_geometry.push({file:name+'.png',sha256:sha256(data),viewport:{...viewport},clip:clip || {x:0,y:0,...viewport},png,...geometry});
}
const mainClip={x:340,y:36,width:940,height:784};
async function settingsPage(id) {
  await click(`#settingsNav [data-settings-section="${id}"]`);
  await until(() => evaluate(`document.querySelector('#settingsContent').dataset.settingsPage===${JSON.stringify(id)} && location.hash.endsWith('/'+${JSON.stringify(id)})`),'Settings '+id);
  await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
}
const scrollSettingsRow=(label,y)=>evaluate(`(() => {const c=document.querySelector('#settingsContent'),l=[...c.querySelectorAll('.setting-label')].find(el=>el.textContent===${JSON.stringify(label)}),r=l?.closest('.setting-row, .settings-core-row');if(!r) throw Error('Missing settings row: '+${JSON.stringify(label)});c.scrollTop+=r.getBoundingClientRect().top-c.getBoundingClientRect().top-${y};})()`);
async function nativeGuard(selector,label) {
  const hash=await evaluate('location.hash');
  await key('n',2,'KeyN');await key('k',2,'KeyK');await key('ArrowLeft',1);
  await check(`${element(selector)}?.open && location.hash===${JSON.stringify(hash)} && document.querySelector('#paletteOverlay').hidden`,label+' blocks background navigation and palette');
}
async function menuRegression(trigger,menu,items,label,outside = '#composerInput') {
  await focus(trigger);await key('Enter');
  await until(() => visible(menu),label+' opened by keyboard');
  await key('ArrowDown');
  await check(`${element(menu)}.contains(document.activeElement)`,label+' arrow key enters menu');
  await key('End');
  await check(`document.activeElement===[...document.querySelectorAll(${JSON.stringify(items)})].at(-1)`,label+' End reaches last action');
  await key('Home');
  await check(`document.activeElement===${element(items)}`,label+' Home reaches first action');
  await key('Escape');
  await check(`(!document.querySelector(${JSON.stringify(menu)}) || ${element(menu)}.hidden) && document.activeElement===${element(trigger)}`,label+' Escape closes and restores trigger focus');
  await click(trigger);await click(outside);
  await check(`(!document.querySelector(${JSON.stringify(menu)}) || ${element(menu)}.hidden) && ${element(trigger)}.getAttribute('aria-expanded')==='false'`,label+' outside click closes');
  await click(trigger);await key('Tab');
  await check(`!document.querySelector(${JSON.stringify(menu)}) || ${element(menu)}.hidden`,label+' Tab dismisses menu');
}
async function checkScheduled() {
  await load('/#/scheduled');await route('scheduled');
  await check(`!!document.querySelector('.codex-scheduled .cs-empty') && !document.querySelector('.schedule-card')`,'Scheduled uses current empty-state module');
  await snapshot('scheduled-reference',mainClip);
  const opener='.cs-new-task[data-dest-action="schedule-new"]';
  await click(opener);
  await check(`document.querySelector('.cs-dialog').open && document.querySelector('.cs-dialog').getBoundingClientRect().width===680 && !document.querySelector('.cs-dialog [name="title"], .cs-dialog [name="project"]') && document.activeElement.matches('[name="prompt"]') && !document.querySelector('.cs-advanced').open && document.querySelector('[data-schedule-submit]').disabled`,'Scheduled native 680px dialog starts with prompt only and collapsed Advanced');
  await focus('.cs-dialog h2');
  await evaluate(`document.activeElement.blur()`);
  await snapshot('scheduled-dialog-reference',{x:300,y:82,width:680,height:425},'.cs-dialog');
  await type('.cs-dialog [name="prompt"]','   \n  ');await key('Enter');
  await check(`document.querySelector('[data-schedule-submit]').disabled && document.querySelector('.cs-dialog').open && !document.querySelector('.cs-task-row')`,'Scheduled whitespace and Enter cannot create a task');
  await nativeGuard('.cs-dialog','Scheduled modal');
  await click('.cs-advanced summary');
  await check(`document.querySelector('.cs-advanced').open && ['notifications','newChat','model','effort'].every(name=>document.querySelector('.cs-advanced [name="'+name+'"]'))`,'Scheduled Advanced exposes four current controls');
  await type('.cs-dialog [name="prompt"]','');await evaluate(`document.activeElement.blur()`);
  await snapshot('scheduled-advanced');
  await snapshot('scheduled-advanced-reference',{x:300,y:42,width:680,height:710},'.cs-dialog');
  await click('.cs-dialog-footer [data-dialog-close]');
  await check(`!document.querySelector('dialog[open]') && document.activeElement===${element(opener)} && !document.querySelector('.cs-task-row')`,'Scheduled Cancel leaves no task and restores focus');
  for(const method of ['Escape','backdrop']) {
    await click(opener);await type('.cs-dialog [name="prompt"]','Discarded synthetic task');
    if(method==='Escape') await key('Escape');else await pointClick(10,50);
    await until(() => evaluate(`!document.querySelector('dialog[open]')`),'Scheduled '+method+' dismissal');
    await check(`document.activeElement===${element(opener)} && !document.querySelector('.cs-task-row')`,'Scheduled '+method+' cancels without mutation and restores focus');
  }
  await click(opener);await type('.cs-dialog [name="prompt"]','Daily fixture review\nReview synthetic changes only.');await key('Enter');
  await check(`document.querySelector('.cs-dialog').open && !document.querySelector('.cs-task-row')`,'Enter in Scheduled prompt inserts text, not an accidental task');
  await change('.cs-dialog [name="frequency"]','Weekly');
  await click('.cs-dialog [name="days"][value="0"]');
  await check(`document.querySelector('[data-schedule-submit]').disabled`,'Weekly task requires at least one day');
  await click('.cs-dialog [name="days"][value="1"]');
  await change('.cs-dialog [name="frequency"]','Custom');await change('.cs-dialog [name="interval"]','0');
  await check(`document.querySelector('[data-schedule-submit]').disabled`,'Custom schedule rejects zero interval');
  await change('.cs-dialog [name="frequency"]','Daily');await click('[data-schedule-submit]');
  await check(`document.querySelectorAll('.cs-task-row').length===1 && document.querySelector('.cs-task-detail h2').textContent==='Daily fixture review' && document.querySelector('.cs-detail-prompt').textContent.includes('synthetic')`,'Scheduled creates title from first prompt line only');
  await click('[data-dest-action="schedule-toggle"]');
  await check(`document.querySelector('.cs-task-status').textContent==='Paused' && document.querySelector('.cs-task-row').textContent.includes('Paused')`,'Scheduled pause updates detail and rail');
  await click('[data-dest-action="schedule-toggle"]');
  await check(`document.querySelector('.cs-task-status').textContent==='Scheduled'`,'Scheduled resume restores active state');
  await click('[data-dest-action="schedule-edit"]');await type('.cs-dialog [name="prompt"]','Edited fixture review');await click('[data-schedule-submit]');
  await check(`document.querySelectorAll('.cs-task-row').length===1 && document.querySelector('.cs-task-detail h2').textContent==='Edited fixture review'`,'Scheduled edit replaces the existing task');
  await click('[data-dest-action="schedule-delete"]');
  await check(`document.querySelector('dialog[open]')?.textContent.includes('Delete') && document.querySelectorAll('.cs-task-row').length===1`,'Scheduled delete requires confirmation before removal');
  await key('Escape');
  await check(`document.querySelectorAll('.cs-task-row').length===1`,'Scheduled cancelled delete preserves task');
  await click('[data-dest-action="schedule-delete"]');await click('dialog[open] button[type="submit"]');
  await check(`!document.querySelector('.cs-task-row') && !!document.querySelector('.cs-empty')`,'Scheduled confirmed delete returns to empty state');
}
async function checkPlugins() {
  await load('/#/plugins');await route('plugins');
  await check(`!!document.querySelector('#settingsContent .codex-market') && !document.querySelector('#settingsContent .settings-section') && document.querySelector('#settingsNav').hidden`,'Standalone Plugins renders market, not legacy Settings section');
  await snapshot('plugins-reference',mainClip);
  await evaluate(`(() => {const host=document.querySelector('#settingsContent'),row=document.querySelector('[data-dest-action="market-detail"][data-plugin="circleci"]').closest('.cm-plugin-row');host.scrollTop+=row.getBoundingClientRect().top-198;})()`);
  await snapshot('plugins-lower-reference',mainClip);
  await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
  await type('[data-dest-input="market-search"]','zz-no-synthetic-plugin');
  await check(`document.activeElement.matches('[data-dest-input="market-search"]') && document.querySelector('.cm-empty h2').textContent==='No plugins found' && !document.querySelector('.cm-plugin-row')`,'Plugin search filters content and keeps focus');
  await snapshot('plugins-no-results');await click('[data-dest-action="market-clear"]');
  await check(`document.querySelector('[data-dest-input="market-search"]').value==='' && !!document.querySelector('[data-plugin="slack"]') && document.activeElement.matches('[data-dest-input="market-search"]')`,'Plugin clear restores catalog and search focus');
  await click('[data-dest-action="market-add-menu"]');
  await check(`document.querySelector('.cm-add-menu button').disabled && document.querySelector('.cm-add-menu button').textContent.includes('Create plugin') && document.activeElement.matches('[data-dest-action="market-add"]')`,'Plugin Add disables Create and focuses actionable marketplace item');
  await snapshot('plugins-add-menu');await key('Escape');
  await check(`!document.querySelector('.cm-add-menu') && document.activeElement.matches('[data-dest-action="market-add-menu"]')`,'Plugin Add Escape restores focus');
  await click('[data-dest-action="market-add-menu"]');await click('[data-dest-action="market-add"]');
  await check(`document.querySelector('.cm-marketplace-dialog h2').textContent==='Add plugin marketplace' && document.querySelector('.cm-dialog [type="submit"]').disabled && document.activeElement.matches('.cm-dialog [name="source"]')`,'Marketplace opens referenced title with focused empty Source and disabled Add');
  await check(`(() => {const r=document.querySelector('.cm-marketplace-dialog').getBoundingClientRect();return r.x===340 && r.y===202 && r.width===600 && r.height===416;})()`,'Marketplace dialog matches referenced 600x416 centered bounds');
  await check(`document.querySelector('.cm-dialog [name="source"]').placeholder==='openai/plugins or git@github.com:org/repo.git' && document.querySelector('.cm-dialog [name="gitRef"]').placeholder==='main' && document.querySelector('.cm-dialog [name="sparsePaths"]').placeholder==='plugins/codex'`,'Marketplace has referenced Source, Git ref and multiline Sparse paths');
  await snapshot('plugins-marketplace-dialog-reference',{x:340,y:202,width:600,height:416},'.cm-marketplace-dialog');
  await snapshot('plugins-marketplace-overlay-reference',{x:300,y:36,width:680,height:584},'.cm-marketplace-dialog');
  await nativeGuard('.cm-dialog','Marketplace modal');
  await type('.cm-dialog [name="source"]','   ');
  await check(`document.querySelector('.cm-dialog [type="submit"]').disabled`,'Marketplace whitespace Source keeps local Add disabled');
  for(const source of ['sample-org/sample-market','git@github.com:sample-org/sample-market.git','C:\\SyntheticFixtures\\market','/tmp/synthetic-market']) {
    await type('.cm-dialog [name="source"]',source);
    await check(`!document.querySelector('.cm-dialog [type="submit"]').disabled && !document.querySelector('[data-dest-action="market-source"]')`,'Marketplace accepts local fixture Source without opening it: '+source);
  }
  await type('.cm-dialog [name="gitRef"]','design-fixture');
  await type('.cm-dialog [name="sparsePaths"]','plugins/alpha\nplugins/beta');await key('Enter');
  await check(`document.querySelector('.cm-dialog').open && !document.querySelector('[data-dest-action="market-source"]') && document.querySelector('.cm-dialog [name="gitRef"]').value==='design-fixture' && document.querySelector('.cm-dialog [name="sparsePaths"]').value.includes('plugins/beta')`,'Marketplace multiline Enter preserves inputs and does not submit');
  await key('Escape');
  await until(() => evaluate(`!document.querySelector('dialog[open]') && document.activeElement.matches('[data-dest-action="market-add-menu"]')`),'Marketplace native Escape close event and focus restoration');
  await check(`!document.querySelector('dialog[open]') && !document.querySelector('[data-dest-action="market-source"]') && document.activeElement.matches('[data-dest-action="market-add-menu"]')`,'Marketplace Escape discards all fields and restores Add focus');
  for(const dismissal of ['cancel','backdrop']) {
    await click('[data-dest-action="market-add-menu"]');await click('[data-dest-action="market-add"]');
    await type('.cm-dialog [name="source"]','sample-org/discarded');
    if(dismissal==='cancel') await click('.cm-dialog-footer [data-dialog-close]');else await pointClick(10,50);
    await until(() => evaluate(`!document.querySelector('dialog[open]') && document.activeElement.matches('[data-dest-action="market-add-menu"]')`),'Marketplace native '+dismissal+' close event and focus restoration');
    await check(`!document.querySelector('dialog[open]') && !document.querySelector('[data-dest-action="market-source"]') && document.activeElement.matches('[data-dest-action="market-add-menu"]')`,'Marketplace '+dismissal+' discards fixture and restores focus');
  }
  await click('[data-dest-action="market-add-menu"]');await click('[data-dest-action="market-add"]');
  await type('.cm-dialog [name="source"]','https://example.com/fixture-market');
  await check(`!document.querySelector('.cm-dialog [type="submit"]').disabled`,'Marketplace accepts synthetic HTTPS Source');
  await click('.cm-dialog [type="submit"]');
  await check(`document.querySelector('[data-dest-action="market-source"]').textContent==='example.com' && document.querySelector('.cm-empty').textContent.includes('No catalog was downloaded') && document.activeElement.matches('[data-dest-action="market-add-menu"]')`,'Marketplace addition is local with explicit no-download empty state and restored focus');
  await load('/#/plugins');await route('plugins');
  await click('[data-dest-action="market-detail"][data-plugin="slack"]');
  await check(`document.querySelector('.cm-detail h1').textContent==='Slack' && document.querySelector('.cm-information').textContent.includes('0.1.7') && document.querySelector('.cm-mcp-row').textContent.includes('Slack')`,'Slack detail has current metadata and MCP row');
  await snapshot('plugins-slack-reference',mainClip);
  await click('[data-dest-action="market-install"][data-plugin="slack"]');
  await check(`document.querySelector('.cm-dialog').textContent.includes('No plugin is installed') && document.querySelector('.cm-dialog [type="submit"]').textContent==='Install preview'`,'Plugin installation requires explicit local-preview confirmation');
  await click('.cm-dialog-footer [data-dialog-close]');
  await check(`!document.querySelector('.cm-preview-notice') && document.querySelector('[data-dest-action="market-install"]').textContent.includes('Install plugin')`,'Cancelled plugin installation leaves catalog unchanged');
  await click('[data-dest-action="market-install"][data-plugin="slack"]');await click('.cm-dialog [type="submit"]');
  await check(`document.querySelector('.cm-preview-notice').textContent.includes('No account or service') && document.querySelector('[data-dest-action="market-install"]').textContent.includes('Installed')`,'Plugin install sets only local preview state');
  await click('[data-dest-action="market-install"][data-plugin="slack"]');
  await check(`document.querySelector('.cm-dialog [type="submit"]').textContent==='Remove preview'`,'Installed plugin opens Remove preview confirmation');
  await click('.cm-dialog [type="submit"]');
  await check(`!document.querySelector('.cm-preview-notice') && document.querySelector('[data-dest-action="market-install"]').textContent.includes('Install plugin')`,'Removing plugin preview restores original uninstalled state');
  await click('[data-dest-action="market-back"]');
  await check(`!!document.querySelector('.cm-plugin-grid') && document.activeElement.matches('[data-dest-action="market-detail"][data-plugin="slack"]')`,'Slack Back restores market and source row focus');
  await click('[data-tab="Plugins"]');await key('ArrowRight');
  await check(`document.querySelector('[data-tab="Skills"]').getAttribute('aria-selected')==='true' && document.querySelector('.cm-empty').textContent.includes('No skills added') && document.activeElement.matches('[data-tab="Skills"]')`,'Market keyboard tabs show explicitly candidate Skills empty state');
  await snapshot('plugins-skills-candidate');await key('ArrowLeft');
  await check(`!!document.querySelector('.cm-plugin-grid')`,'Market keyboard returns from Skills to Plugins');
  await load('/#/settings/plugins');await route('settings');
  await check(`!!document.querySelector('#settingsContent .codex-market') && !document.querySelector('#settingsNav').hidden && !document.querySelector('#settingsContent .settings-section')`,'Settings Plugins reuses actual market with settings navigation');
  for(const fixture of ['loading','error']) {
    await load('/?plugins='+fixture+'#/plugins');await route('plugins');
    await check(`document.querySelector('.cm-empty h2').textContent.includes(${JSON.stringify(fixture==='loading'?'Loading plugins':'load plugins')}) && !document.querySelector('.cm-plugin-row')`,'Plugin '+fixture+' query selects explicit fixture state');
    await snapshot('plugins-'+fixture);await click('[data-dest-action="market-ready"]');
    await check(`!!document.querySelector('.cm-plugin-row') && !document.querySelector('.cm-empty')`,'Plugin '+fixture+' recovery shows local catalog');
  }
}
async function checkCoreSettings() {
  await load('/');await type('#composerInput','Settings source draft');await click('#sidebarSettingsBtn');await route('settings');
  await check(`document.querySelector('#settingsNav').getBoundingClientRect().left===0 && document.querySelector('#settingsNav').getBoundingClientRect().width===340 && getComputedStyle(document.querySelector('#settingsContent')).paddingTop==='72px' && getComputedStyle(document.querySelector('#settingsContent')).paddingLeft==='80px'`,'Settings uses independent 340px navigation and 72/80px content padding');
  const sections=['general','appearance','notifications','voice','configuration','personalization','mini-pets','shortcuts','archived','storage','plugins','computer-use','browser','hooks','code-review','git','environments','worktrees'];
  await check(`JSON.stringify([...document.querySelectorAll('#settingsNav [data-settings-section]')].map(el=>el.dataset.settingsSection))===${JSON.stringify(JSON.stringify(sections))}`,'Settings has exactly 18 primary pages with Hooks / Code Review / Git / Environments / Worktrees order');
  await snapshot('14-settings-nav-reference-crop',{x:0,y:36,width:300,height:666});
  for(const section of sections) {
    await settingsPage(section);
    await check(`!!document.querySelector(${JSON.stringify(section==='plugins'?'#settingsContent .codex-market':'#settingsContent .settings-section')})`,'Settings '+section+' renders its actual module/page');
    await snapshot('settings-'+section);
    if(['general','notifications','voice','mini-pets','shortcuts'].includes(section)) await snapshot('settings-'+section+'-reference',mainClip);
    if(section==='notifications') {
      await click('[data-core-menu="coreTurnNotifications"]');
      await check(`JSON.stringify([...document.querySelectorAll('.settings-core-select-menu [role="menuitemradio"]')].map(item=>item.dataset.coreSelectValue))===${JSON.stringify(JSON.stringify(['Never','Only when unfocused','Always']))} && document.activeElement.getAttribute('aria-checked')==='true'`,'Completion notification menu has referenced options and selected focus');
      await snapshot('settings-notifications-completion-menu-reference',mainClip);await key('Escape');
      await check(`!document.querySelector('.settings-core-select-menu') && document.activeElement.matches('[data-core-menu="coreTurnNotifications"]')`,'Completion menu Escape restores trigger without changing value');
      await click('[data-core-menu="coreNotificationSound"]');
      await check(`JSON.stringify([...document.querySelectorAll('.settings-core-select-menu > button')].map(item=>item.textContent.trim()))===${JSON.stringify(JSON.stringify(['Default','Classic','None','Choose custom sound...']))}`,'Notification sound menu has all four referenced entries');
      await snapshot('settings-notifications-sound-menu-reference',mainClip);
      await key('ArrowDown');await key('Enter');
      await check(`document.querySelector('[data-core-menu="coreNotificationSound"]').textContent==='Classic' && !document.querySelector('.settings-core-select-menu') && document.activeElement.matches('[data-core-menu="coreNotificationSound"]')`,'Sound keyboard selection changes only the local value and restores focus');
      await key('Enter');await key('End');await key('Enter');
      await check(`!document.querySelector('.settings-core-select-menu,dialog[open],#settingsContent input[type="file"]') && document.querySelector('[data-core-menu="coreNotificationSound"]').textContent==='Classic' && document.querySelector('#toastStack').textContent.includes('local UI preview')`,'Custom sound command closes safely without opening a real file picker');
      await key('Enter');await key('Home');await key('Enter');
      await click('[data-core-menu="coreTurnNotifications"]');await key('Home');await key('Enter');
      await check(`document.querySelector('[data-core-menu="coreTurnNotifications"]').textContent==='Never' && !document.querySelector('[data-core-undo]')`,'Completion selection updates its value without adding shortcut history');
      await key('Enter');await key('ArrowDown');await key('Enter');
      await key('Enter');await key('Tab');
      await check(`!document.querySelector('.settings-core-select-menu') && document.activeElement.matches('[data-settings-demo="corePermissionNotifications"]')`,'Notification menu Tab closes and advances to the next preference');
      await click('[data-core-menu="coreNotificationSound"]');await click('.settings-core-head h3');
      await check(`!document.querySelector('.settings-core-select-menu') && document.querySelector('[data-core-menu="coreNotificationSound"]').textContent==='Default'`,'Notification outside click closes menu without selection');
      await evaluate(`document.querySelector('#toastStack').replaceChildren()`);
    }
    if(section==='general') {
      await scrollSettingsRow('Folder for chats outside projects',87);
      await snapshot('settings-general-middle-reference',mainClip);
      await scrollSettingsRow('Launch at login',101);
      await snapshot('settings-general-lower-reference',mainClip);
      await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);
      await click('[data-core-menu="coreSendMessage"]');
      await check(`JSON.stringify([...document.querySelectorAll('.settings-core-select-menu [role="menuitemradio"]')].map(item=>item.textContent.trim()))===${JSON.stringify(JSON.stringify(['Enter','⌃ + Enter for multiline prompts','⌃ + Enter always']))} && document.activeElement.dataset.coreSelectValue==='Enter'`,'General Send message menu has three referenced choices with selected focus');
      await snapshot('settings-general-send-menu-reference',mainClip);
      await key('ArrowDown');await key('Enter');
      await check(`document.querySelector('[data-core-menu="coreSendMessage"]').textContent==='Ctrl+Enter for multiline prompts' && !document.querySelector('.settings-core-select-menu') && document.activeElement.matches('[data-core-menu="coreSendMessage"]')`,'General Send message keyboard choice updates only the local control');
      await key('Enter');await key('Home');await key('Enter');
      await check(`document.querySelector('[data-core-menu="coreSendMessage"]').textContent==='Enter' && !document.querySelector('[data-core-undo]')`,'General Send message restores Enter without shortcut history');
      await snapshot('settings-general-bottom-reference',mainClip);
      await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
    }
    if(section==='appearance') await snapshot('settings-appearance-reference',{x:300,y:36,width:980,height:784});
  }
  await settingsPage('configuration');
  for(const section of ['providers','capabilities','usage','about']) {
    await click(`#settingsContent [data-settings-section="${section}"]`);
    await check(`document.querySelector('#settingsContent').dataset.settingsPage===${JSON.stringify(section)} && !document.querySelector('#settingsNav [data-settings-section="${section}"]') && !!document.querySelector('.settings-subpage-nav')`,'Own extension '+section+' remains nested under Configuration, not Codex primary parity');
    await snapshot('extension-'+section);await click('.settings-subpage-nav [data-settings-section="configuration"]');
  }
  await type('[data-settings-search]','');
  for(const letter of 'data archived') await cdp('Input.insertText',{text:letter});
  await check(`document.activeElement.matches('[data-settings-search]') && !!document.querySelector('#settingsNav [data-settings-section="archived"]') && !document.querySelector('#settingsNav [data-settings-section="appearance"]')`,'Settings multiword navigation search retains input focus');
  await type('[data-settings-search]','<script>unmatched fixture</script>');
  await check(`!!document.querySelector('.settings-search-empty') && !document.querySelector('#settingsNav script')`,'Settings empty search safely escapes synthetic markup');
  await snapshot('15-settings-search-empty');await key('Escape');
  await check(`document.querySelector('#app').dataset.route==='settings' && document.querySelectorAll('#settingsNav [data-settings-section]').length===18`,'Settings search Escape clears before closing page');
  await settingsPage('general');
  await check(`document.querySelector('[data-settings-demo="coreFullAccess"]').checked && document.querySelector('[data-settings-demo="coreDefaultPermissions"]').disabled`,'General full access disables dependent default permission control');
  await click('[data-settings-demo="coreFullAccess"]');
  await check(`!document.querySelector('[data-settings-demo="coreFullAccess"]').checked && !document.querySelector('[data-settings-demo="coreDefaultPermissions"]').disabled`,'General turning off full access enables default permissions');
  await click('[data-settings-demo="coreDefaultPermissions"]');await click('[data-settings-demo="coreFullAccess"]');
  await check(`document.querySelector('[data-settings-demo="coreFullAccess"]').checked && document.querySelector('[data-settings-demo="coreDefaultPermissions"]').disabled`,'General restoring full access reapplies dependency');
  await click('[data-core-follow-up="Queue"]');
  await check(`document.querySelector('[data-core-follow-up="Queue"]').getAttribute('aria-pressed')==='true' && document.querySelector('[data-core-follow-up="Steer"]').getAttribute('aria-pressed')==='false'`,'Follow-up segmented control selects Queue exclusively');
  await click('[data-core-follow-up="Steer"]');
  const originalFolder=await evaluate(`document.querySelector('[data-core-folder-display]').textContent`);
  await click('[data-core-action="folder"]');await type('[data-core-folder-input]','relative/fixture');await click('[data-core-action="save-folder"]');
  await check(`document.querySelector('[data-core-folder-input]').getAttribute('aria-invalid')==='true' && document.querySelector('[data-core-folder-error]').textContent.includes('local folder')`,'Local folder rejects relative paths with inline feedback');
  await nativeGuard('[data-core-dialog]','Folder modal');
  await type('[data-core-folder-input]','C:\\Projects\\CancelledFixture');await key('Escape');
  await check(`document.querySelector('[data-core-folder-display]').textContent===${JSON.stringify(originalFolder)} && document.activeElement.matches('[data-core-action="folder"]')`,'Folder Escape discards edits and restores Change focus');
  await click('[data-core-action="folder"]');await type('[data-core-folder-input]','C:\\Projects\\SyntheticFixture');await click('[data-core-action="save-folder"]');
  await check(`document.querySelector('[data-core-folder-display]').textContent===${JSON.stringify('C:\\Projects\\SyntheticFixture')} && !document.querySelector('dialog[open]')`,'Folder Save updates synthetic local label only');
  await settingsPage('voice');
  await check(`document.querySelector('[data-core-page="voice"]').textContent.includes('Dictation unavailable') && !document.querySelector('[data-core-page="voice"] input, [data-core-page="voice"] select, [data-core-page="voice"] button')`,'Voice correctly shows unavailable dictation without fake recording controls');
  await settingsPage('shortcuts');
  const scrollShortcutRow=(selector,y)=>evaluate(`(() => {const c=document.querySelector('#settingsContent'),r=document.querySelector(${JSON.stringify(selector)}).closest('.settings-core-row');c.scrollTop+=r.getBoundingClientRect().top-c.getBoundingClientRect().top-${y};})()`);
  const shortcutMiddleAnchors = {
    Chat:[['temporary-chat',184],['add-photos',206],['clear-unreads',228]],
    Coding:[['coding-toggle-changes',184],['coding-create-branch',206],['coding-import-from-prism',196]],
    Navigation:[['navigation-back',221],['navigation-previous-tab',176],['navigation-switch-chat-focus',222]],
    Documents:[['documents-copy-document-link',184]],
    Other:[['other-new-project',184]],
    Browsers:[],
  };
  const shortcutCategories = [
    ['Chat','Send message','Decline request',33], ['Voice','Toggle composer inline dictation','Toggle composer inline dictation',1],
    ['Dots','Open your dot','Delete dot',2], ['Navigation','Toggle sidebar','Switch to Work',32],
    ['Browsers','Focus browser address bar','Open web link in default browser',8], ['Documents','Send annotations','Duplicate presentation selection',18],
    ['Coding','Open terminal','Environment action 9',29], ['Other','Undo last action','MCP',17],
  ];
  for (const [category,first,last,count] of shortcutCategories) {
    await click(`[data-core-category="${category}"]`);
    await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
    await check(`document.querySelector('.settings-core-shortcut-results').textContent.includes(${JSON.stringify(first)}) && document.querySelector('.settings-core-shortcut-results').textContent.includes(${JSON.stringify(last)}) && !document.querySelector('.settings-core-empty') && document.querySelectorAll('.settings-core-shortcut-results .setting-row').length===${count}`,'Shortcut '+category+' has all referenced rows and endpoints');
    await snapshot('shortcuts-'+category.toLowerCase()+'-top-reference',mainClip);
    await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);
    await check(`(() => {const host=document.querySelector('#settingsContent'),search=document.querySelector('.settings-core-search').getBoundingClientRect();return host.scrollTop===0 || (search.top>=125 && search.top<=135 && search.bottom<=host.getBoundingClientRect().bottom);})()`,'Shortcut '+category+' keeps search available after scrolling');
    await snapshot('shortcuts-'+category.toLowerCase()+'-bottom-reference',mainClip);
    if (!['Voice','Dots'].includes(category)) {
      for (let step=1; step<=6; step+=1) {
        const anchor=(shortcutMiddleAnchors[category]||[])[step-1];
        if (anchor) await scrollShortcutRow(`[data-core-edit="${anchor[0]}"]`,anchor[1]);
        else await evaluate(`(() => {const host=document.querySelector('#settingsContent');host.scrollTop=host.scrollHeight;})()`);
        await snapshot('shortcuts-'+category.toLowerCase()+'-middle-'+step+'-reference',mainClip);
      }
    }
  }
  await click('[data-core-category="Documents"]');
  await scrollShortcutRow('[data-core-edit="documents-numbered-list"]',241);
  await snapshot('shortcuts-documents-seam-reference',mainClip);
  await click('[data-core-category="Navigation"]');
  for (const [id,name] of [['navigation-focus-tab-1-9','focus-tabs'],['navigation-go-to-chat-1-9','go-to-chat'],['navigation-go-to-recent-chat-1-6','recent-chats']]) {
    await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);
    const trigger=`[data-core-menu="${id}"]`,menu=`[data-core-select="${id}"] .settings-core-select-menu`;
    await menuRegression(trigger,menu,menu+' button','Shortcut '+name,'[data-core-page] h3');
    await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);
    await click(trigger);await evaluate('document.activeElement.blur()');await snapshot('shortcuts-menu-'+name+'-reference',mainClip);await key('Escape');
  }
  await click('[data-core-category="Browsers"]');
  await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);
  const linkTrigger='[data-core-menu="browsers-open-web-link-in-default-browser"]',linkMenu='[data-core-select="browsers-open-web-link-in-default-browser"] .settings-core-select-menu';
  await menuRegression(linkTrigger,linkMenu,linkMenu+' button','Shortcut browser link','[data-core-page] h3');
  await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);await click(linkTrigger);await evaluate('document.activeElement.blur()');await snapshot('shortcuts-menu-browser-link-reference',mainClip);await key('Escape');
  await click('[data-core-category="All"]');
  await check(`document.querySelectorAll('.settings-core-shortcut-results .setting-row').length===140`,'All shortcuts includes 139 referenced commands plus Send message without expanding grouped commands');
  await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
  await type('[data-core-shortcut-search]','');
  for(const letter of 'Temporary') await cdp('Input.insertText',{text:letter});
  await check(`document.activeElement.matches('[data-core-shortcut-search]') && document.querySelectorAll('.settings-core-shortcut-row').length===1 && document.querySelector('.settings-core-shortcut-row').textContent.includes('Temporary')`,'Shortcut search filters meaningful rows without losing typing focus');
  await type('[data-core-shortcut-search]','no synthetic binding');
  await check(`document.querySelector('.settings-core-empty').textContent==='No shortcuts found.'`,'Shortcut search empty state');await key('Escape');
  await click('[data-core-category="All"]');await key('ArrowRight');
  await check(`document.activeElement.matches('[data-core-category="Chat"]') && document.querySelector('[data-core-category="Chat"]').getAttribute('aria-selected')==='true'`,'Shortcut category keyboard uses roving selected focus');
  await key('End');
  await check(`document.activeElement.matches('[data-core-category="Other"]') && document.querySelector('.settings-core-shortcut-results').textContent.includes('Undo last action') && !document.querySelector('.settings-core-empty')`,'Shortcut End selects the referenced Other category');await key('Home');
  await click('[data-core-category="Chat"]');
  await click('[data-core-record-search]');
  await snapshot('shortcuts-search-recorder-reference',mainClip);
  await key('n',2,'KeyN');
  await check(`document.querySelector('[data-core-shortcut-search]').value==='Ctrl+N' && location.hash.endsWith('/shortcuts') && document.querySelectorAll('.settings-core-shortcut-row').length===1`,'Shortcut recorder filters Ctrl+N instead of launching new chat');await key('Escape');
  const edit='[data-core-edit="new-chat"][data-core-index="0"]';
  await click(edit);
  await check(`!document.querySelector('dialog[open]') && document.activeElement.matches('[data-core-recorder]') && !!document.querySelector('[data-core-cancel-editor]')`,'Shortcut edit uses referenced inline recorder and Cancel');
  await snapshot('shortcuts-editor-reference',mainClip);
  await key('n',10,'KeyN');
  await check(`document.querySelector('[data-core-recorder]').value==='Ctrl+Shift+N' && document.querySelector('[data-core-recorder]').getAttribute('aria-invalid')==='true' && document.querySelector('[data-core-shortcut-error]').textContent.includes('Already assigned') && location.hash.endsWith('/shortcuts')`,'Shortcut inline edit rejects conflict and prevents global new chat');
  await snapshot('shortcuts-conflict');await click('[data-core-cancel-editor]');
  await check(`document.querySelector('.settings-core-binding kbd').textContent==='Ctrl+N' && document.activeElement.matches(${JSON.stringify(edit)})`,'Shortcut Cancel preserves original binding and focus');
  await click(edit);await key('Escape');
  await check(`!document.querySelector('[data-core-recorder]') && document.activeElement.matches(${JSON.stringify(edit)}) && location.hash.endsWith('/shortcuts')`,'Shortcut editor Escape cancels before leaving settings');
  await click(edit);await key('y',10,'KeyY');
  await check(`document.querySelector('.settings-core-binding kbd').textContent==='Ctrl+Shift+Y' && !document.querySelector('[data-core-recorder]') && document.activeElement.matches(${JSON.stringify(edit)})`,'Shortcut valid recording applies local binding and restores edit focus');
  await click('[data-core-remove="new-chat"][data-core-index="0"]');
  await check(`![...document.querySelectorAll('.settings-core-binding kbd')].some(el=>el.textContent==='Ctrl+Shift+Y') && !!document.querySelector('[data-core-undo]')`,'Shortcut delete exposes Undo');await click('[data-core-undo]');
  await check(`document.querySelector('.settings-core-binding kbd').textContent==='Ctrl+Shift+Y'`,'Shortcut Undo restores deleted binding');
  await click('[data-core-category="Navigation"]');
  for (const [id,count] of [['navigation-focus-tab-1-9',9],['navigation-go-to-chat-1-9',9],['navigation-go-to-recent-chat-1-6',6]]) {
    await click(`[data-core-menu="${id}"]`);await click(`[data-core-customize="${id}"]`);
    await check(`document.querySelectorAll('[data-core-edit^="${id}-"]').length===${count} && !document.querySelector('.settings-core-select-menu')`,'Shortcut '+id+' Customize expands individual slot bindings in the list');
  }
  await check(`document.querySelectorAll('.settings-core-group-child').length===24`,'Three shortcut groups expose all 24 individual slots');
  await scrollShortcutRow('[data-core-edit="navigation-focus-tab-1-9-1"]',487);
  await snapshot('shortcuts-customize-tabs-reference',{x:0,y:36,width:1280,height:784});
  await scrollShortcutRow('[data-core-edit="navigation-focus-tab-1-9-6"]',210);
  await snapshot('shortcuts-customize-go-to-chat-reference',mainClip);
  await scrollShortcutRow('[data-core-edit="navigation-go-to-chat-1-9-5"]',210);
  await snapshot('shortcuts-customize-recent-chats-reference',mainClip);
  await click('[data-core-menu="navigation-focus-tab-1-9"]');await click('[data-core-select-value="Alt+1–9"]');
  await check(`document.querySelector('[data-core-edit="navigation-focus-tab-1-9-9"]').previousElementSibling.textContent==='Alt+9'`,'Shortcut range preset updates all nine child bindings');
  await click('[data-core-undo]');
  await check(`document.querySelector('[data-core-edit="navigation-focus-tab-1-9-9"]').previousElementSibling.textContent==='Ctrl+9' && document.querySelector('[data-core-menu="navigation-focus-tab-1-9"]').textContent.includes('Ctrl+1–9')`,'Shortcut Undo restores range selection and child bindings together');
  await click('[data-core-category="Chat"]');
  const undoBeforeSend=await evaluate(`!!document.querySelector('[data-core-undo]')`);
  await focus('[data-core-menu="coreSendMessage"]');await key('Enter');
  await check(`[...document.querySelectorAll('.settings-core-select-menu [role="menuitemradio"]')].length===3 && document.activeElement.dataset.coreSelectValue==='Enter'`,'Shortcut Chat reuses the referenced Send message choices');
  await key('ArrowDown');await key('ArrowDown');await key('Enter');
  await check(`document.querySelector('[data-core-menu="coreSendMessage"]').textContent==='Ctrl+Enter always' && !document.querySelector('.settings-core-select-menu')`,'Shortcut Chat Send message choice closes and restores focus');
  await focus('[data-core-menu="coreSendMessage"]');await key('Enter');await key('Home');await key('Enter');
  await check(`document.querySelector('[data-core-menu="coreSendMessage"]').textContent==='Enter' && !!document.querySelector('[data-core-undo]')===${undoBeforeSend}`,'Composer Enter and approval Enter coexist without shortcut history');
  await key('Escape');await route('chat');
  await check(`document.querySelector('#composerInput').value==='Settings source draft'`,'Back to app restores source draft after settings pages and modals');
}
async function checkExtraSettings() {
  await load('/#/settings/appearance');await route('settings');
  await check(`document.querySelector('[data-extra-action="advanced"]').getAttribute('aria-expanded')==='false' && document.querySelector('#extra-advanced-content').hidden`,'Appearance starts with Advanced collapsed');
  for(const name of ['Theme','Accent','Font']) {
    const trigger=`[data-extra-menu="${name}"]`;
    await click(trigger);await key('End');
    await check(`${element(trigger)}.nextElementSibling.contains(document.activeElement) && ${element(trigger)}.getAttribute('aria-expanded')==='true'`,'Appearance '+name+' menu keyboard focus stays within menu');await key('Escape');
    await check(`${element(trigger)}.getAttribute('aria-expanded')==='false' && document.activeElement===${element(trigger)} && document.querySelector('#app').dataset.route==='settings'`,'Appearance '+name+' Escape restores trigger without leaving settings');
    await click(trigger);await click('.extra-appearance .settings-section-head h3');
    await check(`${element(trigger)}.nextElementSibling.hidden`,'Appearance '+name+' outside click closes');
  }
  await click('[data-extra-menu="Font"]');await click('[data-extra-key="extraFont"][data-extra-value="Arial"]');
  await check(`document.querySelector('[data-extra-menu="Font"]').textContent.includes('Arial') && document.activeElement.matches('[data-extra-menu="Font"]')`,'Appearance font selection updates local control and restores focus');
  await click('[data-extra-menu="Font"]');await click('[data-extra-key="extraFont"][data-extra-value="System"]');
  for(const mode of ['light','dark','system']) {
    await click(`[data-extra-key="extraColorMode"][data-extra-value="${mode}"]`);
    await check(`document.querySelector('[data-extra-value="${mode}"][data-extra-key="extraColorMode"]').getAttribute('aria-pressed')==='true' && document.querySelectorAll('[data-extra-key="extraColorMode"][aria-pressed="true"]').length===1 && document.documentElement.dataset.theme===${JSON.stringify(mode==='dark'?'moss':'paper')}`,'Appearance '+mode+' selection changes only local preview color mode');
  }
  await click('[data-extra-action="advanced"]');await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
  await check(`!document.querySelector('#extra-advanced-content').hidden && document.querySelector('[data-extra-number="extraUiSize"]').value==='14' && document.querySelector('[data-extra-number="extraCodeSize"]').value==='12'`,'Appearance Advanced exposes current initial typography');
  await snapshot('settings-appearance-advanced-reference',mainClip);
  for(const name of ['Theme','Font']) {
    await click(`[data-extra-menu="${name}"]`);
    await evaluate(`document.activeElement.blur()`);
    await snapshot('settings-appearance-'+name.toLowerCase()+'-reference',mainClip);
    await key('Escape');
  }
  await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);
  await snapshot('settings-appearance-bottom-reference',mainClip);
  await check(`document.querySelectorAll('[aria-label="Content font style"], [aria-label="Code font style"]').length===2 && [...document.querySelectorAll('[aria-label="Content font style"], [aria-label="Code font style"]')].every(el=>el.disabled)`,'Appearance typography includes both disabled Regular style controls');
  await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
  await change('[data-extra-number="extraUiSize"]','99');
  await check(`document.querySelector('[data-extra-number="extraUiSize"]').value==='24'`,'Appearance font size clamps local numeric input');await change('[data-extra-number="extraUiSize"]','14');
  await click('[data-extra-action="advanced"]');
  await check(`document.querySelector('#extra-advanced-content').hidden`,'Appearance Advanced closes again');
  await settingsPage('mini-pets');
  await until(() => evaluate(`document.querySelectorAll('.extra-pet-row img').length===9 && [...document.querySelectorAll('.extra-pet-row img')].every(img=>img.complete && img.naturalWidth>0)`),'nine pet assets loaded');
  await check(`document.querySelectorAll('.extra-pet-row').length===9 && [...document.querySelectorAll('.extra-pet-row img')].every(img=>img.complete && img.naturalWidth>0) && document.querySelector('[data-extra-pet="codex"]').disabled`,'Mini has nine loaded local pet assets and Codex selected');
  await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);await snapshot('settings-mini-pets-lower-reference',mainClip);
  await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
  await click('[data-extra-pet="dewey"]');
  await check(`document.querySelector('[data-extra-pet="dewey"]').disabled && !document.querySelector('[data-extra-pet="codex"]').disabled`,'Mini pet selection is exclusive');
  await click('[data-extra-action="wake-mini"]');
  await check(`document.querySelector('.extra-mini-preview img').getAttribute('src').endsWith('/dewey.png') && document.querySelector('.extra-mini-preview').textContent.includes('local preview')`,'Wake Mini displays selected local pet preview');
  await change('[data-extra-range="extraPetSize"]','60');
  await check(`document.querySelector('[data-extra-range="extraPetSize"]').value==='60'`,'Mini size input retains local value');
  await snapshot('mini-awake-candidate');await click('.extra-mini-preview [data-extra-action="wake-mini"]');
  await check(`!document.querySelector('.extra-mini-preview') && document.querySelector('[data-extra-range="extraPetSize"]').value==='60'`,'Mini close sleeps companion and preserves size across rerender');
  await settingsPage('computer-use');
  await check(`document.querySelectorAll('.extra-computer-use input').length===1 && document.querySelector('.extra-computer-use input').disabled && !document.querySelector('.extra-computer-use input').checked && document.querySelector('.extra-computer-use').textContent.includes('Google Chrome') && !document.querySelector('.extra-computer-use select')`,'Computer use has one disabled Google Chrome control, not a setup candidate');
  await dimensions(1280,600);await snapshot('settings-computer-use-reference',{x:340,y:36,width:940,height:564});
  await settingsPage('browser');await snapshot('settings-browser-reference',{x:340,y:36,width:940,height:564});await dimensions(1280,820);
  await scrollSettingsRow('Local URL open destination',85);
  await snapshot('settings-browser-middle-reference',mainClip);
  await evaluate(`document.querySelector('#settingsContent').scrollTop=1e6`);await snapshot('settings-browser-lower-reference',mainClip);
  await evaluate(`document.querySelector('#settingsContent').scrollTop=0`);
  await check(`document.querySelector('.extra-disabled-integration input').disabled && !document.querySelector('.extra-disabled-integration input').checked && ['General','Autofill and passwords','Extensions','Downloads','Browser permissions'].every(text=>[...document.querySelectorAll('.extra-browser h4')].some(el=>el.textContent.includes(text)))`,'Browser has unavailable integration plus all current groups');
  const actions=['import-browser','clear-browsing','browsing-history','password-manager','contact-info','extensions','download-location','download-history','site-settings'];
  for(const action of actions) {
    await click(`[data-extra-action="${action}"]`);
    await check(`document.querySelector('.extra-dialog').open && document.querySelector('.extra-dialog').textContent.includes('Local design preview') && document.querySelector('.extra-dialog').textContent.includes('No personal data')`,'Browser '+action+' opens safe explicitly candidate dialog');
    if(action==='password-manager') await nativeGuard('.extra-dialog','Browser candidate modal');
    await key('Escape');
    await check(`!document.querySelector('dialog[open]') && document.activeElement.matches('[data-extra-action="${action}"]') && location.hash.endsWith('/browser')`,'Browser '+action+' Escape restores opener');
  }
  await click('[data-extra-action="clear-browsing"]');await click('.extra-dialog [type="submit"]');
  await check(`document.querySelector('.extra-local-status').textContent.includes('Real browsing data is unchanged')`,'Clear browsing data confirms local-only feedback');
}
async function checkWorkspace() {
  await load('/');
  await check(`document.querySelector('#main').getBoundingClientRect().left===340 && document.querySelector('#browserWorkspace').getBoundingClientRect().left===661`,'340px sidebar and 320px split builder');
  await check(`!document.querySelector('.suggestions') && !!document.querySelector('#scheduledNavBtn') && !!document.querySelector('.browser-terminal-card')`,'Latest navigation and split welcome replace old candidate suggestion screen');
  await snapshot('01-welcome-1280');await snapshot('01-welcome-reference-crop',{x:300,y:0,width:980,height:820});
  await menuRegression('#workspaceSwitcher','#workspaceSwitcherMenu','#workspaceSwitcherMenu button','Workspace switcher');
  await menuRegression('[data-desktop-menu="File"]','[role="menu"][aria-label="File"]','[role="menu"][aria-label="File"] [role="menuitem"]','Desktop File');
  await menuRegression('[data-workspace-action="open-menu"]','#browserActionsMenu','#browserActionsMenu [role="menuitem"]','Browser actions');
  await type('#composerInput','First new-chat design draft');await click('[data-workspace-action="expand"]');
  await check(`document.querySelector('#main').classList.contains('browser-full-view') && document.querySelector('#floatingChat').contains(document.querySelector('#composer')) && document.querySelector('#composerInput').value==='First new-chat design draft'`,'Full view reuses same draft and composer');
  await snapshot('02-full-view');await snapshot('02-full-view-reference-crop',{x:340,y:0,width:940,height:820});
  await menuRegression('[data-workspace-action="chat-options"]','#workspaceChatOptions','#workspaceChatOptions [role="menuitem"]','Floating Chat options');
  await click('[data-workspace-action="chat-options"]');
  await check(`document.querySelectorAll('#workspaceChatOptions > button').length===4`,'Floating Chat has four reference option rows');await snapshot('03-floating-options');
  await click('#workspaceChatOptions [data-workspace-action="permission"]');
  await check(`!document.querySelector('#approvalPopover').hidden`,'Floating permission submenu opens without immediate outside dismissal');await key('Escape');
  await click('[data-workspace-action="collapse-chat"]');await snapshot('04-floating-collapsed');
  await check(`document.querySelector('#floatingChat').classList.contains('is-collapsed')`,'Floating Chat collapses');await click('[data-workspace-action="collapse-chat"]');
  await click('[data-workspace-action="chat"]');
  await check(`document.querySelector('#main').classList.contains('browser-chat-selected') && document.querySelector('#composerInput').value==='First new-chat design draft'`,'Chat breadcrumb keeps draft');await snapshot('05-chat-breadcrumb');
  await click('[data-workspace-tab]');await click('[data-workspace-action="exit"]');await click('.browser-terminal-card');
  await type('.workspace-terminal-input','echo synthetic-terminal');await key('Enter');
  await check(`document.querySelector('.workspace-terminal pre').textContent.includes('synthetic-terminal')`,'Terminal fixture echo changes local display');
  await type('.workspace-terminal-input','not-a-real-command');await key('Enter');
  await check(`document.querySelector('.workspace-terminal pre').textContent.includes('no shell process is running')`,'Terminal explicitly refuses real command execution');await snapshot('06-terminal');
  const terminalTab=await evaluate(`document.querySelector('[data-workspace-tab]').dataset.workspaceTab`);
  await click('[data-workspace-action="new-tab"]');
  await check(`document.querySelectorAll('.browser-tab').length===2 && document.querySelector('.browser-tabs').textContent.includes('PowerShell')`,'New tab preserves Terminal without stale blank browser');
  await type('[data-browser-address]','https://example.com/first');await key('Enter');await click('[data-workspace-action="page-counter"]');
  await type('[data-browser-address]','https://example.com/second');await key('Enter');
  await type('[data-browser-address]','file:///not-allowed');await key('Enter');
  await check(`document.querySelector('.browser-error').textContent.includes('HTTP or HTTPS')`,'Invalid browser address has visible safe-protocol feedback');
  await click('[data-workspace-action="back"]');
  await check(`!document.querySelector('.browser-error') && document.querySelector('[data-browser-address]').value==='https://example.com/first' && !!document.querySelector('.browser-design-page')`,'Back after invalid address clears stale error and restores valid history');
  await click('[data-workspace-action="forward"]');await snapshot('07-browser-preview');await click('[data-workspace-action="expand"]');
  await type('#composerInput','Synthetic first send preserves welcome workspace');await click('#sendBtn');
  await until(() => evaluate(`location.hash.startsWith('#/chat/') && !location.hash.includes('/new/')`),'new fixture session');
  const createdHash=await evaluate('location.hash');
  const createdId=createdHash.split('/').at(-1);
  await check(`document.querySelector('#main').classList.contains('browser-full-view') && document.querySelectorAll('.browser-tab').length===2 && document.querySelector('[data-browser-address]').value==='https://example.com/second' && document.querySelector('#sendBtn').classList.contains('is-running')`,'FIRST send adopts welcome full view, tabs and active browser address');
  await click('#sendBtn');await click(`[data-workspace-tab="${terminalTab}"]`);
  await check(`document.querySelector('.workspace-terminal pre').textContent.includes('synthetic-terminal')`,'FIRST send preserves terminal history');
  await click('.browser-tab:last-child [data-workspace-tab]');await click('[data-workspace-action="back"]');
  await check(`document.querySelector('[data-browser-address]').value==='https://example.com/first'`,'FIRST send preserves browser history');await click('[data-workspace-action="forward"]');
  await click('[data-session="s2"]');await type('#composerInput','Independent fixture draft');await click(`[data-session="${createdId}"]`);
  await check(`document.querySelector('#main').classList.contains('browser-full-view') && document.querySelectorAll('.browser-tab').length===2 && document.querySelector('[data-browser-address]').value==='https://example.com/second' && document.querySelector('#composerInput').value===''`,'Session switch restores adopted full view and independent empty composer');
  await click('[data-workspace-action="exit"]');await click('[data-workspace-action="hide"]');
  await check(`!document.querySelector('#main').classList.contains('has-browser-workspace')`,'Hide browser restores chat-only layout');await snapshot('08-browser-hidden');await click('#toggleBrowserBtn');
  await click('[data-session="s2"]');
  await menuRegression('[data-session-menu]','.session-menu-popover','.session-menu-popover [role="menuitem"]','Session actions');
  await key('k',2,'KeyK');await until(() => visible('#paletteOverlay'),'palette');await key('Escape');
  await check(`document.querySelector('#paletteOverlay').hidden && document.activeElement!==document.body && !document.activeElement.closest('[hidden]') && document.activeElement.getClientRects().length>0`,'Palette Escape restores a visible focus target');
  await click('#sidebarSearchBtn');await route('search');await key('k',2,'KeyK');await until(() => visible('#paletteOverlay'),'search palette');await pointClick(5,70);
  await check(`document.querySelector('#paletteOverlay').hidden && document.activeElement.matches('#sessionSearch')`,'Palette backdrop restores visible Search focus');
  await type('#sessionSearch','sandbox');
  await check(`document.querySelector('.search-result strong').textContent.toLowerCase().includes('sandbox') && !!document.querySelector('mark')`,'Search highlights synthetic title matches');await snapshot('09-search');
  await click('.search-result');await route('chat');await click('#backBtn');await route('search');await click('#forwardBtn');await route('chat');
  await click('#projectNavBtn');await route('projects');await snapshot('10-projects');
  await click('#addProjectBtn');await type('dialog [name="name"]','Synthetic design project');await type('dialog [name="path"]','C:\\Projects\\SyntheticDesign');await click('dialog button[type="submit"]');
  await check(`document.querySelector('#sidebarProjects').textContent.includes('Synthetic design project')`,'Add project updates only fixture navigation');
}
async function checkChatRegressions() {
  await load('/#/chat/s2');await click('[data-session="s4"]');
  const hash=await evaluate('location.hash');
  await click('[data-session-menu]');await click('[data-session-action="delete"]');await until(() => visible('#dialogOverlay'),'delete session dialog');
  await key('ArrowLeft',1);await sleep(150);
  await check(`location.hash===${JSON.stringify(hash)} && !document.querySelector('#dialogOverlay').hidden && document.querySelector('#dialogDesc').textContent.includes('Review plugin ABI changes')`,'Delete modal blocks Alt+Left and keeps its original target');
  await key('n',2,'KeyN');await key('k',2,'KeyK');
  await check(`location.hash===${JSON.stringify(hash)} && document.querySelector('#paletteOverlay').hidden`,'Delete modal blocks new chat and palette shortcuts');
  await click('#dialogConfirm');
  await check(`!document.querySelector('[data-session="s4"]') && !!document.querySelector('[data-session="s2"]')`,'Delete confirmation removes target s4, never previous chat s2');
  await load('/#/chat/s1');await click('[data-workspace-action="expand"]');
  await check(`getComputedStyle(document.querySelector('#composerMeta')).display==='none' && !document.querySelector('#floatingChat').hidden`,'Floating approval composer metadata is hidden by CSS, not merely an attribute');await snapshot('floating-approval');
  await click('[data-workspace-action="chat"]');await click('[data-approval="deny"]');
  await check(`!!document.querySelector('.approval-resolved.denied') && !document.querySelector('[data-approval]') && !document.querySelector('#sendBtn').classList.contains('is-running')`,'Approval deny settles local fixture without running tool');
  await load('/#/chat/s1');await click('[data-approval="allow"]');
  await check(`!!document.querySelector('.approval-resolved.approved') && document.querySelector('#sendBtn').classList.contains('is-running') && !!document.querySelector('.working-line')`,'Approval allow moves fixture to running');
  await until(() => evaluate(`!document.querySelector('#sendBtn').classList.contains('is-running')`),'approval completion');
  await check(`!!document.querySelector('.approval-resolved.approved') && !document.querySelector('.working-line')`,'Approval allow simulated completion settles composer');
  await load('/#/chat/s3');await click('#sendBtn');
  await check(`!document.querySelector('#sendBtn').classList.contains('is-running') && document.querySelectorAll('.notice-line').length>=1 && !!document.querySelector('[data-retry-tool]')`,'Running Stop pauses fixture and makes interrupted tool retryable');
  const stopped=await evaluate(`document.querySelector('#conversation').textContent.split('Generation stopped').length`);
  await key('Escape');await key('Escape');
  await check(`document.querySelector('#conversation').textContent.split('Generation stopped').length===${stopped} && !document.querySelector('.working-line')`,'Repeated cancel after stop is idempotent');
  await click('[data-retry-tool]');
  await check(`document.querySelector('#sendBtn').classList.contains('is-running') && !!document.querySelector('.working-line')`,'Tool retry synchronizes working transcript and Stop composer');
  await click('#sendBtn');await sleep(1400);
  await check(`!document.querySelector('#sendBtn').classList.contains('is-running') && !document.querySelector('.working-line') && !!document.querySelector('[data-retry-tool]')`,'Stopping retry cancels timers so late completion cannot resurrect run');
  await load('/#/chat/s7');await click('[data-retry-tool]');
  await until(() => evaluate(`!document.querySelector('#sendBtn').classList.contains('is-running')`),'failed tool recovery');
  await check(`!document.querySelector('[data-retry-tool]') && !document.querySelector('.working-line')`,'Failed tool retry can complete normally');
  await load('/#/chat/s2');await click('[data-regenerate-message]');
  await check(`!!document.querySelector('.working-line') && document.querySelector('#sendBtn').classList.contains('is-running') && document.querySelector('#sendBtn use').getAttribute('href')==='#i-stop'`,'Assistant retry immediately synchronizes working state with Stop composer');
  await click('#sendBtn');await key('Escape');await sleep(900);
  await check(`!document.querySelector('.working-line') && !document.querySelector('#sendBtn').classList.contains('is-running') && document.querySelector('#sendBtn use').getAttribute('href')==='#i-arrow-up'`,'Assistant retry stop and repeated Escape remain stopped after reply deadline');
}
async function checkResponsive() {
  await load('/');
  for(const [width,height] of [[1440,900],[1728,1000],[880,620],[620,800],[390,844]]) {
    await dimensions(width,height);await key('n',2,'KeyN');
    await check(`document.querySelector('#main').getBoundingClientRect().right<=innerWidth+1`,`workspace fits ${width}x${height}`);await snapshot(`welcome-${width}x${height}`);
    if(width===880) {
      await click('[data-workspace-action="expand"]');await snapshot('17-narrow-full-view');
      await check(`document.querySelector('.exit-full-view').getBoundingClientRect().right<=innerWidth`,'880px full-view exit remains reachable');await click('[data-workspace-action="exit"]');
      await key(',',2,'Comma');await route('settings');await snapshot('18-narrow-settings');await key('Escape');await route('chat');
    }
    if(width===620) {
      // At this width split browser is intentionally hidden; titlebar must expose full view.
      await click('#toggleBrowserBtn');
      await check(`document.querySelector('#main').classList.contains('browser-full-view') && !document.querySelector('#browserWorkspace').hidden && document.querySelector('#browserWorkspace').getBoundingClientRect().width>0 && document.querySelector('.exit-full-view').getBoundingClientRect().right<=innerWidth`,'620px titlebar browser toggle reaches usable full view, not invisible split panel');
      await snapshot('browser-620-full-view');await click('[data-workspace-action="exit"]');
    }
  }
  if(!await visible('#sidebarSearchBtn')) await click('#toggleSidebarBtn');
  await click('#sidebarSearchBtn');await route('search');
  await check(`document.querySelector('#app').classList.contains('sidebar-collapsed')`,'Narrow navigation closes sidebar drawer');
  await type('#sessionSearch','<script>no-match</script>');
  await check(`!!document.querySelector('.page-empty') && !document.querySelector('#destinationResults script')`,'Empty Search safely escapes synthetic input');
  await dimensions(1280,820);await load('/?setup=windows');
  await snapshot('19-welcome-windows-setup');await snapshot('19-welcome-windows-reference-crop',{x:300,y:0,width:980,height:820});
  await click('[data-preview-setup]');
  await check(`document.querySelector('#toastStack').textContent.includes('Windows setup preview only') && document.querySelector('#toastStack').textContent.includes('No installation or system configuration') && !!document.querySelector('.windows-setup-card')`,'Windows Continue gives explicit local-only feedback without pretending setup completed');
}
(async () => {
  try {
    assert(browserPath,'Set BROWSER to an installed Edge/Chrome/Chromium executable.');
    server=http.createServer((req,res) => {
      let file;
      try {file=decodeURIComponent(new URL(req.url,'http://127.0.0.1').pathname).replace(/^\//,'') || 'index.html';} catch {res.writeHead(400).end();return;}
      // Exact frozen allowlist, no path joins from requests, traversal, symlinks or arbitrary files.
      if(!assets.has(file) || !mime[path.extname(file)] || /(^|\/)\.\.?($|\/)|\\/.test(file)) {result.missing_assets.push(file);res.writeHead(404).end();return;}
      res.setHeader('Content-Type',mime[path.extname(file)]);res.setHeader('Cache-Control','no-store');res.setHeader('X-Content-Type-Options','nosniff');res.end(assets.get(file));
    });
    await new Promise((resolve) => server.listen(0,'127.0.0.1',resolve));url=`http://127.0.0.1:${server.address().port}`;
    browser=spawn(browserPath,['--headless=new','--disable-gpu','--no-sandbox','--no-first-run','--no-default-browser-check','--disable-background-networking','--disable-component-update','--disable-sync','--disable-extensions','--disable-features=Translate,OptimizationHints,MediaRouter','--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1, EXCLUDE localhost','--remote-debugging-port=0','--remote-debugging-address=127.0.0.1',`--user-data-dir=${profile}`,'about:blank'],{stdio:['ignore','ignore','pipe']});
    browser.stderr.on('data',(chunk) => {browserStderr=(browserStderr+chunk.toString()).slice(-4000);});browser.on('error',(error) => result.errors.push(error.message));
    const port=await until(() => {const file=path.join(profile,'DevToolsActivePort');return fs.existsSync(file) && Number(fs.readFileSync(file,'utf8').split('\n')[0]);},'browser port',15000);
    const targets=await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();socket=new WebSocket(targets.find((target)=>target.type==='page').webSocketDebuggerUrl);
    await new Promise((resolve,reject) => {socket.onopen=resolve;socket.onerror=reject;});
    socket.onmessage=({data}) => {
      const message=JSON.parse(data);
      if(message.id) {const call=pending.get(message.id);if(!call)return;pending.delete(message.id);clearTimeout(call.timeout);if(message.error)call.reject(new Error(JSON.stringify(message.error)));else call.resolve(message.result);}
      else if(message.method==='Runtime.exceptionThrown') result.errors.push(message.params.exceptionDetails.exception?.description || message.params.exceptionDetails.text);
      else if(message.method==='Runtime.consoleAPICalled' && message.params.type==='error') result.errors.push(message.params.args.map((arg)=>arg.value || arg.description).join(' '));
      else if(message.method==='Network.requestWillBeSent') {const target=message.params.request.url;if(/^(https?|wss?):/.test(target) && new URL(target).origin!==url) result.external_requests.push(target);}
    };
    await cdp('Page.enable');await cdp('Runtime.enable');await cdp('Network.enable');await cdp('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:'light'},{name:'prefers-reduced-motion',value:'reduce'}]});await dimensions(1280,820);
    await checkWorkspace();await checkScheduled();await checkPlugins();await checkCoreSettings();await checkExtraSettings();await checkChatRegressions();await checkResponsive();
    await check(`[...document.images].every(img=>img.complete && img.naturalWidth>0)`,'All currently rendered safe PNG assets decode successfully');
    assert.deepEqual(result.errors,[],'no browser runtime errors');assert.deepEqual(result.external_requests,[],'no external requests');assert.deepEqual(result.missing_assets,[],'no missing local source/assets');
    result.status='pass';console.log(`PASS ${result.checks.length} design checks; this is not complete 1:1 acceptance.`);
  } catch(error) {
    result.status='fail';result.failure=error.stack;console.error(error.stack);process.exitCode=1;
    if(socket?.readyState===WebSocket.OPEN) {result.failure_state=await evaluate(`({route:document.querySelector('#app')?.dataset.route,hash:location.hash,focus:document.activeElement?.outerHTML.slice(0,500)})`).catch(()=>null);console.error('Browser state:',result.failure_state);await snapshot('failure').catch(()=>{});}
    if(result.errors.length) console.error(result.errors);if(!socket) console.error(browserStderr);
  } finally {
    try {result.final_source_sha256=hashes();assert.deepEqual(result.final_source_sha256,result.source_sha256,'source/asset inventory and bytes must remain unchanged throughout validation');result.sources_unchanged=true;} catch(error) {result.sources_unchanged=false;result.status='fail';result.failure=(result.failure || '')+'\n'+error.stack;process.exitCode=1;console.error(error.message);}
    if(output) {fs.mkdirSync(output,{recursive:true});fs.writeFileSync(path.join(output,'result.json'),JSON.stringify(result,null,2));}
    if(socket?.readyState===WebSocket.OPEN) {try {await cdp('Browser.close');} catch {}socket.close();}
    if(browser && browser.exitCode===null) browser.kill();if(server) await new Promise((resolve)=>server.close(resolve));
    for(const call of pending.values()) {clearTimeout(call.timeout);call.reject(new Error('Browser closed'));}
    for(let attempt=0;attempt<10;attempt++) {try {fs.rmSync(profile,{recursive:true,force:true});break;} catch {await sleep(200);}}
  }
})();

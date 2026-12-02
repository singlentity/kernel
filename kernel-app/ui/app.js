/* ================= KERNEL UI ================= */
const TG_SVG = '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M21.9 4.3 18.6 19.8c-.2 1.1-.9 1.4-1.8.9l-5-3.7-2.4 2.3c-.3.3-.5.5-1 .5l.4-5.1 9.3-8.4c.4-.4-.1-.6-.6-.2L5.9 13.3l-5-1.6c-1.1-.3-1.1-1.1.2-1.6L20.6 2.6c.9-.3 1.7.2 1.3 1.7z"/></svg>';

const TABS = [
  {id:'home', name:'Главная'},
  {id:'boost', name:'Ускорение'},
  {id:'startup', name:'Автозагрузка'},
  {id:'fresh', name:'Старт'},
  {id:'clean', name:'Очистка'},
  {id:'uwp', name:'Приложения'},
  {id:'edge', name:'Edge, Store, OneDrive'},
  {id:'apps', name:'Программы'},
  {id:'log', name:'Журнал'},
];

/* ---- мост к Go (или мок для превью) ---- */
async function go(name, ...args){
  if (typeof window[name] === 'function') return await window[name](...args);
  return (typeof MOCK!=='undefined' && MOCK[name]) ? MOCK[name](...args) : null;
}

let STATE = {tab:'home', uwp:[], tweaks:[], fresh:[], clean:[]};
const esc = s => String(s??'').replace(/[&<>"]/g, c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
const plural = (n,a,b,c) => { const m=n%10, h=n%100; return m===1&&h!==11?a:(m>=2&&m<=4&&(h<12||h>14)?b:c); };

/* ================= КАРКАС ================= */
function renderTabs(){
  const bad = STATE.fpsBad||0;
  document.getElementById('tabs').innerHTML = TABS.map(t=>
    `<div class="tab ${t.id===STATE.tab?'active':''}" data-tab="${t.id}">${t.name}${t.id==='home'&&bad?`<span class="cnt" title="Найдено проблем">${bad}</span>`:''}</div>`
  ).join('');
  document.querySelectorAll('.tab').forEach(el=>el.onclick=()=>switchTab(el.dataset.tab));
}
function switchTab(id){ STATE.tab=id; renderTabs(); renderPage(); document.getElementById('content').scrollTop=0; }

// Скелет вместо крутилки: сразу видно, какой формы будет страница
const skeleton = (n=5) => `<div class="skel">${Array.from({length:n},()=>`<div class="row"><div class="body"><div class="sk w1"></div><div class="sk w2"></div></div><div class="sk sw"></div></div>`).join('')}</div>`;
const HEADS = {
  home:['Проверка FPS',''], boost:['Ускорение',''], startup:['Автозагрузка',''], fresh:['Старт',''], clean:['Очистка',''],
  uwp:['Встроенные приложения',''], edge:['Edge, Store, OneDrive',''], apps:['Программы',''], log:['Журнал','']
};

async function renderPage(){
  const c = document.getElementById('content');
  const tab = STATE.tab;
  c.innerHTML = '<div class="page">'+(tab==='home'?'':head(HEADS[tab][0]))+skeleton()+'</div>';
  const p = c.firstChild;
  const r = {home:renderHome, boost:renderBoost, startup:renderStartup, fresh:renderFresh, clean:renderClean, uwp:renderUwp, edge:renderEdge, apps:renderApps, log:renderLog}[tab];
  if (r) await r(p);
}
const head = (h,p) => `<div class="page-head"><h1>${h}</h1>${p?`<p>${p}</p>`:''}</div>`;
const sec = (title, n, right, body, note) => `<div class="sec"><div class="sec-h"><h2>${title}</h2>${n!==''&&n!=null?`<span class="n">${n}</span>`:''}${right?`<span class="r">${right}</span>`:''}</div>${note?`<div class="sec-note">${note}</div>`:''}${body}</div>`;
const sw = (attr, checked) => `<label class="switch"><input type="checkbox" ${attr} ${checked?'checked':''}><i></i></label>`;

/* ================= ГЛАВНАЯ ================= */
async function renderHome(p){
  const [s, bal] = await Promise.all([go('sysInfo'), go('balance')]);
  const b = bal||{};
  const balTxt = {gpu:'Упор в видеокарту.', cpu:'Упор в процессор.', balanced:'Связка сбалансирована.'}[b.kind];
  p.innerHTML = `
  <div class="home-top">
    <div class="lead">
      <h1>Найдём, что отнимает FPS, и исправим.</h1>
      <p>KERNEL проверяет то, что реально влияет на кадры: память, монитор, питание, VBS, драйвер. Кнопка ниже применяет рекомендованные настройки из «Ускорения» и отключает лишнее в фоне. Каждую настройку можно откатить.</p>
      <button class="btn primary lg" onclick="runBoostAll()">Настроить автоматически</button>
      <div class="hint">Перед изменениями создаётся точка восстановления Windows.</div>
    </div>
    <dl class="kv">
      <div><dt>Процессор</dt><dd>${esc(s.cpu)}</dd></div>
      <div><dt>Видеокарта</dt><dd>${esc(s.gpu).replace(/ \+ /g,'<br>')}</dd></div>
      <div><dt>Память</dt><dd>${esc(s.ram)}</dd></div>
      <div><dt>Windows</dt><dd>${esc(s.os)} ${esc(s.build)}</dd></div>
      ${balTxt?`<div class="bal"><b>${balTxt}</b> ${esc(b.verdict)}</div>`:''}
    </dl>
  </div>
  <div id="fps">${sec('Проверка FPS','','','<div class="wait">Проверяю память, экран, питание и драйвер…</div>'+skeleton(4))}</div>
  <div class="tg-home">
    <span class="tg-ic">${TG_SVG}</span>
    <div class="tx"><b>Telegram-канал @kernel1lab</b>Новые версии KERNEL, гайды по сборке и настройке ПК.</div>
    <button class="btn tg" onclick="openTg()">Открыть канал</button>
  </div>`;
  renderFps();
}

async function renderFps(force){
  if (force || !STATE.fps) STATE.fps = await go('fpsCheck') || [];
  const el = document.getElementById('fps'); if (!el) return;
  const list = STATE.fps;
  const bad = list.filter(c=>c.status==='bad'||c.status==='warn').length;
  STATE.fpsBad = bad; renderTabs();
  const word = {bad:'Проблема', warn:'Стоит проверить', ok:'В порядке', info:'Нет данных'};
  const summary = bad ? `${plural(bad,'Найдена','Найдено','Найдено')} ${bad} ${plural(bad,'проблема','проблемы','проблем')}` : 'Проблем не найдено';
  el.innerHTML = sec('Проверка FPS', '', summary+` · <a class="link" onclick="renderFps(true)">проверить снова</a>`,
    list.map(c=>`
    <div class="row ck ${c.status}">
      <span class="st ${c.status}">${word[c.status]||''}</span>
      <div class="body">
        <div class="t"><span class="name">${esc(c.title)}</span></div>
        ${c.hint?`<div class="desc">${esc(c.hint)}</div>`:''}
      </div>
      <div class="side">
        <span class="val">${esc(c.value)}</span>
        ${c.fix?`<button class="btn ${c.status==='bad'?'primary':''} sm" onclick="fixCheck('${esc(c.fix)}')">${esc(c.fixTxt||'Исправить')}</button>`:''}
      </div>
    </div>`).join(''));
}

const XMP_HELP = 'Перезагрузите ПК и зайдите в BIOS: обычно клавиша Delete или F2 при включении. Найдите пункт XMP (Intel) или EXPO / DOCP (AMD). Чаще всего он на первой странице или в разделе Ai Tweaker, Extreme Tweaker или OC. Выберите «Profile 1», сохраните клавишей F10 и перезагрузитесь. Если после этого ПК не запустится, BIOS сам вернёт старые настройки через пару попыток.';

async function fixCheck(fix){
  if (fix.startsWith('tab:')) return switchTab(fix.slice(4));
  if (fix.startsWith('url:')) return go('openUrl', fix.slice(4));
  if (fix==='help:xmp') { openOverlay('',''); return showResult({ok:true, msg:XMP_HELP}, 'Как включить XMP / EXPO'); }
  if (fix==='tweak:vbs' && !(await confirmVbs())) return;
  const reboot = fix==='tweak:vbs' || fix==='tweak:hags';
  await act('Исправляю…', '', ()=>go('fpsFix', fix), reboot, false);
  STATE.fps = null; renderFps(true);
}

/* ================= УСКОРЕНИЕ ================= */
async function renderBoost(p){
  const tw = await go('tweaks') || []; STATE.tweaks = tw;
  const groups = [...new Set(tw.map(t=>t.group))];
  p.innerHTML = head('Ускорение',
    'Постоянные настройки Windows для игр и меньшей фоновой нагрузки. Включённый переключатель означает, что пункт будет применён; выключенный у применённого пункта означает откат. Ничего не меняется, пока вы не нажмёте «Применить».') + `
  <div class="toolbar">
    <button class="btn primary" id="applyBtn" onclick="applyBoost()">Применить</button>
    <button class="btn quiet" onclick="revertTweaks()">Откатить всё</button>
    <span class="aside" id="procCount"></span>
  </div>
  ${groups.map(g=>{ const items=tw.filter(t=>t.group===g);
    return sec(g, 'применено '+items.filter(t=>t.applied).length+' из '+items.length, '', items.map(tweakRow).join('')); }).join('')}`;
  bindDirty('[data-tw]', STATE.tweaks, 'applyBtn');
  go('procCount').then(n=>{ const e=document.getElementById('procCount'); if(e&&n) e.innerHTML='процессов сейчас: <b>'+n+'</b>'; });
  refreshVbsStatus();
}
function tweakRow(t){
  const vbs = t.vbs ? `
    <div class="vbs-line">Сейчас: <span class="now" id="vbs-status">проверяю…</span>
      <a class="link" onclick="toggleDetails('${t.id}',this)">Подробнее</a>
      <a class="link" onclick="doVbsRevert()">Вернуть как было</a></div>
    <div class="details" id="det-${t.id}" style="display:none">${esc(t.details).replace(/\n/g,'<br>')}</div>` : '';
  return `<div class="row">
    <div class="body">
      <div class="t"><span class="name">${esc(t.name)}</span>
        ${t.applied?'<span class="tag on">применено</span>':''}
        ${t.reboot?'<span class="tag">после перезагрузки</span>':''}
        <span class="tag pend" data-pend></span></div>
      <div class="desc">${esc(t.desc)}</div>${vbs}
    </div>
    <div class="side">${sw(`data-tw="${t.id}"`, t.applied || (t.on && !STATE.boostTouched))}</div>
  </div>`;
}

// Общая логика «переключатели → Применить (N)» для Ускорения и Старта
function changes(sel, list){
  const apply=[], revert=[];
  document.querySelectorAll(sel).forEach(el=>{
    const id = el.dataset.tw || el.dataset.fr;
    const t = list.find(x=>x.id===id); if(!t) return;
    if (el.checked && !t.applied) apply.push(id);
    if (!el.checked && t.applied) revert.push(id);
    const pend = el.closest('.row').querySelector('[data-pend]');
    if (pend) pend.textContent = el.checked===!!t.applied ? '' : (el.checked ? 'будет применено' : 'будет откачено');
  });
  return {apply, revert};
}
function bindDirty(sel, list, btnId){
  const upd = ()=>{ const {apply, revert}=changes(sel, list), n=apply.length+revert.length, b=document.getElementById(btnId);
    if(!b) return; b.disabled=!n; b.textContent = n ? `Применить (${n})` : 'Всё применено'; };
  document.querySelectorAll(sel).forEach(el=>el.onchange=upd); upd();
}
async function applyBoost(){
  const {apply, revert} = changes('[data-tw]', STATE.tweaks);
  if (!apply.length && !revert.length) return;
  if (apply.includes('vbs') && !(await confirmVbs())) return;
  const rb = [...apply,...revert].some(i=>(STATE.tweaks.find(t=>t.id===i)||{}).reboot);
  STATE.boostTouched = true; STATE.fps = null;
  await act('Применяю настройки…', [apply.length?'включаю: '+apply.length:'', revert.length?'откатываю: '+revert.length:''].filter(Boolean).join(', '), async()=>{
    let r = {ok:true, msg:''};
    if (apply.length) r = await go('applyTweaks', apply) || r;
    if (revert.length) { const r2 = await go('revertTweaks', revert); r = {ok:true, msg:[r.msg, r2&&r2.msg].filter(Boolean).join(' ')}; }
    return r;
  }, rb);
}
function confirmVbs(){
  return confirmDialog('Отключить VBS?',
    'Это ослабит защиту Windows от вредоносных драйверов и некоторых атак. Перестанут работать WSL2, Hyper-V, Windows Sandbox и Android-эмуляторы на базе Hyper-V. Нужна перезагрузка. Вернуть можно в «Ускорении», ссылка «Вернуть как было».',
    'Отключить VBS');
}
function toggleDetails(id,a){
  const d=document.getElementById('det-'+id); if(!d) return;
  const show=d.style.display==='none'; d.style.display=show?'block':'none';
  if(a) a.textContent=show?'Скрыть':'Подробнее';
}
async function refreshVbsStatus(){
  const el=document.getElementById('vbs-status'); if(!el) return;
  try{ const s=await go('vbsStatus'); el.textContent=(s&&s.text)||'не удалось определить'; }catch(e){ el.textContent='не удалось определить'; }
}
async function doVbsRevert(){ await act('Возвращаю VBS…','Восстанавливаю исходное состояние.', ()=>go('vbsRevert'), true); }

/* ================= АВТОЗАГРУЗКА ================= */
async function renderStartup(p){
  const list = await go('startupList') || []; STATE.startup = list;
  const on = list.filter(x=>x.on).length;
  p.innerHTML = head('Автозагрузка',
    'Программы, которые запускаются вместе с Windows и висят в фоне всё время. Выключайте всё, что не нужно сразу после включения ПК: лаунчеры, обновлялки, мессенджеры. Программа не удаляется и запускается вручную как обычно. Переключатель срабатывает сразу, так же выключает и Диспетчер задач.') + `
  <div class="toolbar"><span class="aside" style="margin-left:0">запускается с Windows: <b id="st-on">${on}</b> из <b>${list.length}</b></span></div>
  ${sec('Программы', '', '', list.length ? list.map(x=>`
    <div class="row">
      <div class="body">
        <div class="t"><span class="name">${esc(x.name)}</span>${x.all?'<span class="tag">для всех пользователей</span>':''}</div>
        <div class="cmd" title="${esc(x.cmd)}">${esc(x.cmd)}</div>
      </div>
      <div class="side">${sw(`data-st="${esc(x.id)}"`, x.on)}</div>
    </div>`).join('') : '<div class="row"><div class="desc">В автозагрузке ничего нет.</div></div>',
    'Обычно стоит оставить: драйвер звука, антивирус, программы для мыши и клавиатуры, если пользуетесь их настройками.')}`;
  p.querySelectorAll('[data-st]').forEach(el=>el.onchange=async()=>{
    el.disabled=true;
    const r = await go('startupSet', el.dataset.st, el.checked);
    el.disabled=false;
    if (r && r.ok===false){ el.checked=!el.checked; openOverlay('',''); showResult(r); }
    const it = STATE.startup.find(x=>x.id===el.dataset.st); if(it) it.on=el.checked;
    const c=document.getElementById('st-on'); if(c) c.textContent=STATE.startup.filter(x=>x.on).length;
  });
}

/* ================= СТАРТ ================= */
async function renderFresh(p){
  const items = await go('freshList') || []; STATE.fresh = items;
  const groups = [...new Set(items.map(f=>f.group||'Настройки'))];
  p.innerHTML = head('Старт: свежая Windows',
    'Моя базовая настройка после переустановки: пустой Пуск с Корзиной, мелкие значки, чистый рабочий стол. Проводник перезапустится.') + `
  <div class="toolbar">
    <button class="btn primary" onclick="doFreshAll()">Сделать как у меня</button>
    <button class="btn" id="freshBtn" onclick="doFreshSelected()">Применить</button>
  </div>
  ${groups.map(g=>{ const its=items.filter(f=>(f.group||'Настройки')===g);
    return sec(g, 'применено '+its.filter(f=>f.applied).length+' из '+its.length, '', its.map(f=>`
    <div class="row">
      <div class="body"><div class="t"><span class="name">${esc(f.name)}</span>${f.applied?'<span class="tag on">применено</span>':''}<span class="tag pend" data-pend></span></div>
        <div class="desc">${esc(f.desc)}</div></div>
      <div class="side">${sw(`data-fr="${f.id}"`, f.applied || (f.rec && !STATE.freshTouched))}</div>
    </div>`).join('')); }).join('')}`;
  bindDirty('[data-fr]', STATE.fresh, 'freshBtn');
}
async function doFreshAll(){
  STATE.freshTouched = true;
  await act('Настраиваю Windows…','Проводник перезапустится.', async()=>{
    const list = await go('freshList') || [];
    return go('freshApply', list.filter(f=>f.rec||f.applied).map(f=>f.id));
  }, false);
}
async function doFreshSelected(){
  STATE.freshTouched = true;
  const ids=[...document.querySelectorAll('[data-fr]:checked')].map(e=>e.dataset.fr);
  await act('Применяю…', 'Проводник перезапустится.', ()=>go('freshApply',ids));
}

/* ================= ОЧИСТКА ================= */
async function renderClean(p){
  const items = await go('cleanScan') || []; STATE.clean=items;
  const total = items.reduce((a,b)=>a+b.bytes,0);
  p.innerHTML = head('Очистка', 'Временные файлы, кэши и журналы, которые Windows и программы пересоздадут сами. Удаляются безвозвратно, занятые программами файлы пропускаются.') + `
  <div class="toolbar">
    <button class="btn primary" onclick="runClean()">Очистить отмеченное</button>
    <span class="aside">найдено: <b>${fmtSize(total)}</b></span>
  </div>
  ${sec('Что удалить', '', '', items.map(c=>`
    <div class="row">
      <div class="body"><div class="t"><span class="name">${esc(c.name)}</span></div><div class="desc">${esc(c.desc)}</div></div>
      <div class="side"><span class="val">${fmtSize(c.bytes)}</span>${sw(`data-cl="${c.id}"`, c.on)}</div>
    </div>`).join(''))}
  ${sec('Авто-очистка','','',`<div class="row">
    <div class="body"><div class="t"><span class="name">Чистить временные файлы раз в неделю</span><span class="tag" id="ac-state"></span></div>
      <div class="desc">Задача в планировщике Windows: по воскресеньям в 12:00 KERNEL сам очистит папки TEMP, без окна. Выключение удаляет задачу.</div></div>
    <div class="side">${sw('id="ac" onchange="doToggleAutoClean(this)"', false)}</div></div>`)}`;
  go('autoCleanStatus').then(on=>acShow(!!on));
}
function acShow(on){
  const e=document.getElementById('ac'), s=document.getElementById('ac-state'); if(!e) return;
  e.checked=on; s.textContent=on?'включена':''; s.className='tag'+(on?' on':'');
}
async function doToggleAutoClean(el){ el.disabled=true; const on=await go('toggleAutoClean'); el.disabled=false; acShow(!!on); }

/* ================= ПРИЛОЖЕНИЯ (UWP) ================= */
async function renderUwp(p){
  const list = await go('uwpList') || []; STATE.uwp=list;
  const installed = list.filter(a=>a.installed).length;
  p.innerHTML = head('Встроенные приложения', 'Приложения Microsoft, которые идут с Windows. Отмеченные будут удалены. Серые уже удалены.') + `
  <div class="toolbar">
    <button class="btn primary" onclick="doRemoveUwp()">Удалить отмеченные</button>
    <button class="btn quiet sm" onclick="uwpPreset()">Отметить только мусор</button>
    <button class="btn quiet sm" onclick="uwpAll(true)">Отметить все</button>
    <button class="btn quiet sm" onclick="uwpAll(false)">Снять все</button>
    <span class="aside">выбрано <b id="uwp-sel">0</b>, установлено <b>${installed}</b></span>
  </div>
  <div class="sec"><div class="checks">${list.map(a=>`
    <div class="ci ${a.installed?'':'off'} ${a.sel&&a.installed?'sel':''}" data-pkg="${a.id}" ${a.installed?'':'data-dis="1"'}>
      <span class="box"></span><span class="nm">${esc(a.name)}</span>${a.installed?'':'<span class="tag">удалено</span>'}
    </div>`).join('')}
  </div></div>`;
  p.querySelectorAll('.ci').forEach(el=>{ if(!el.dataset.dis) el.onclick=()=>{el.classList.toggle('sel');updateUwpCount();}; });
  updateUwpCount();
}
function updateUwpCount(){ const e=document.getElementById('uwp-sel'); if(e) e.textContent=document.querySelectorAll('.ci.sel[data-pkg]').length; }
function uwpAll(v){ document.querySelectorAll('.ci[data-pkg]:not([data-dis])').forEach(el=>el.classList.toggle('sel',v)); updateUwpCount(); }
function uwpPreset(){ document.querySelectorAll('.ci[data-pkg]:not([data-dis])').forEach(el=>{
  el.classList.toggle('sel', !!(STATE.uwp.find(a=>a.id===el.dataset.pkg)||{}).junk); }); updateUwpCount(); }

/* ================= EDGE / STORE / ONEDRIVE ================= */
async function renderEdge(p){
  const st = await go('edgeStatus') || {};
  const row = (k, on, name, text, important) => `
    <div class="row">
      <div class="body">
        <div class="t"><span class="name">${name}</span><span class="tag ${on?'':'on'}">${on?'установлен':'удалён'}</span></div>
        <div class="desc">${text}</div>
        <div class="desc"><span class="imp">Важно.</span> ${important}</div>
      </div>
      <div class="side">${on?`<button class="btn primary" onclick="doRemoveComp('${k}')">Удалить</button>`:`<button class="btn" disabled>Удалён</button>`}</div>
    </div>`;
  p.innerHTML = head('Edge, Store, OneDrive', 'Удаляются их же деинсталляторами, после удаления KERNEL проверяет, что программы действительно нет.') +
  sec('Компоненты Microsoft', '', '',
    row('onedrive', st.onedrive, 'OneDrive', 'Облако Microsoft, которое запускается с Windows и синхронизирует папки в фоне. KERNEL удаляет его, убирает из Проводника и не даёт установиться заново.', 'Файлы, которые хранятся только в облаке (значок облака), после удаления будут недоступны. Скачайте нужное заранее. Файлы на диске останутся в папке OneDrive.') +
    row('edge', st.edge, 'Microsoft Edge', 'Удаляет Edge, отключает его автообновление и запрещает Windows Update ставить его снова.', 'Сначала поставьте другой браузер во вкладке «Программы».') +
    row('store', st.store, 'Microsoft Store', 'Удаляет магазин приложений. Программы ставятся через вкладку «Программы».', 'Перестанут обновляться встроенные приложения из магазина.'));
}

/* ================= ПРОГРАММЫ ================= */
async function renderApps(p){
  const apps = await go('appsList') || []; STATE.apps=apps;
  const row = a=>`
    <div class="app-r">
      <div class="ico" style="background:${a.bg};color:${a.fg}">${esc(a.letter)}</div>
      <div class="body"><div class="nm">${esc(a.name)}</div><div class="ds" title="${esc(a.installed&&a.path?a.path:a.desc)}">${esc(a.installed&&a.path?a.path:a.desc)}</div></div>
      ${a.installed
        ? `<span class="tag on">установлено</span><button class="btn sm" onclick="doLaunch('${a.id}')">Открыть</button>`
        : `<span class="tag">${a.offline?'скачан':''}</span><button class="btn sm" onclick="doInstall('${a.id}')">Установить</button>`}
    </div>`;
  const n = apps.filter(a=>a.installed).length;
  p.innerHTML = head('Программы', 'Официальные установщики, тихая установка и проверка, что программа встала. Скачанное лежит в папке <b>«KERNEL Программы»</b> на рабочем столе, повторно ставится без интернета.') + `
  <div class="toolbar">
    <button class="btn" onclick="doDownloadAll()">Скачать всё для офлайна</button>
    <span class="aside">установлено <b>${n}</b> из <b>${apps.length}</b></span>
  </div>
  ${sec('Приложения','','',`<div class="apps">${apps.filter(a=>a.cat!=='Браузер').map(row).join('')}</div>`)}
  ${sec('Браузеры','','',`<div class="apps">${apps.filter(a=>a.cat==='Браузер').map(row).join('')}</div>`)}`;
}

/* ================= ЖУРНАЛ ================= */
async function renderLog(p){
  const log = await go('logLines') || [];
  p.innerHTML = head('Журнал', 'Всё, что сделал KERNEL. Файл: <span class="mono">%LOCALAPPDATA%\\KERNEL\\journal.log</span>') + `
  <div class="privacy"><b>Что KERNEL отправляет в интернет.</b>
    <p>Только две вещи: проверку новой версии на GitHub и скачивание программ, которые вы сами выбрали во вкладке «Программы», с их официальных сайтов. KERNEL не собирает и не отправляет никаких данных о вас и вашем компьютере. Все изменения записываются сюда и хранятся только на этом ПК.</p></div>
  ${sec('Действия', log.length, '', `<div class="log">${log.map(l=>`<div class="ln"><span class="ts">${esc(l.ts)}</span><span class="lv ${esc(l.lv)}">${esc(l.lv)}</span><span class="msg">${esc(l.msg)}</span></div>`).join('')||'<div class="ln"><span class="msg">Пока пусто.</span></div>'}</div>`)}`;
  const lg=p.querySelector('.log'); if(lg) lg.scrollTop=lg.scrollHeight;
}

/* ================= ВЫПОЛНЕНИЕ ================= */
function fmtSize(b){ if(b>1e9)return (b/1073741824).toFixed(1)+' ГБ'; if(b>1e6)return Math.round(b/1048576)+' МБ'; return Math.round(b/1024)+' КБ'; }

let OV_BUSY=false;
function openOverlay(title, sub){
  OV_BUSY=true;
  const h=document.getElementById('p-title'); h.className=''; h.textContent=title;
  document.getElementById('p-cur').textContent=sub||'Не закрывайте KERNEL.';
  document.getElementById('p-busy').style.display='block';
  document.getElementById('p-ok').style.display='none';
  document.getElementById('overlay').classList.add('show');
}
function showResult(r, title){
  const ok = r && r.ok!==false;
  const h=document.getElementById('p-title'); h.className=title?'':(ok?'ok':'err');
  h.textContent= title || (ok?'Готово':'Не получилось');
  document.getElementById('p-cur').textContent=(r&&r.msg)||'Подробности в «Журнале».';
  document.getElementById('p-busy').style.display='none';
  document.getElementById('p-ok').style.display='inline-flex';
  OV_BUSY=false;
}
function closeOverlay(){ if(OV_BUSY) return; document.getElementById('overlay').classList.remove('show'); }
function confirmDialog(title,text,okLabel){
  return new Promise(resolve=>{
    const ov=document.getElementById('confirmOverlay');
    document.getElementById('cf-title').textContent=title;
    document.getElementById('cf-text').textContent=text;
    const ok=document.getElementById('cf-ok'),cancel=document.getElementById('cf-cancel');
    ok.textContent=okLabel||'Продолжить';
    const done=v=>{ ov.classList.remove('show'); ok.onclick=null; cancel.onclick=null; resolve(v); };
    ok.onclick=()=>done(true); cancel.onclick=()=>done(false);
    ov.classList.add('show');
  });
}
function showReboot(){ document.getElementById('rebootBar').classList.add('show'); }
function hideReboot(){ document.getElementById('rebootBar').classList.remove('show'); }
async function doReboot(){ await go('reboot'); openOverlay('',''); showResult({ok:true,msg:'Компьютер перезагрузится через 20 секунд. Сохраните файлы. Отменить: Win+R, команда shutdown /a'}, 'Перезагрузка'); }

async function act(title, sub, fn, needReboot, rerender=true){
  if(OV_BUSY) return;
  openOverlay(title, sub);
  let r;
  try{ r = await fn(); }catch(e){ r={ok:false,msg:String(e)}; }
  if(r===true||r===undefined||r===null) r={ok:true};
  if(r===false) r={ok:false};
  showResult(r);
  if(needReboot && r.ok!==false){ showReboot(); document.getElementById('p-cur').textContent=(r.msg?r.msg+' ':'')+'Заработает после перезагрузки.'; }
  if(rerender) renderPage();
}

async function runBoostAll(){ STATE.fps=null; await act('Настраиваю систему…','Создаю точку восстановления и применяю рекомендованные настройки. Обычно 1–2 минуты.', ()=>go('applyAll'), true); }
async function revertTweaks(){ STATE.fps=null; await act('Откатываю…','', async()=>{ await go('revertAll'); return {ok:true,msg:'Все применённые настройки KERNEL откачены.'}; }); }
async function runClean(){ const ids=[...document.querySelectorAll('[data-cl]:checked')].map(e=>e.dataset.cl); if(!ids.length) return;
  await act('Очищаю…','', ()=>go('clean',ids)); }
async function doRemoveUwp(){ const ids=[...document.querySelectorAll('.ci.sel[data-pkg]')].map(e=>e.dataset.pkg); if(!ids.length) return;
  await act('Удаляю приложения…', 'Выбрано: '+ids.length+'. Каждое удаление проверяется.', ()=>go('removeUwp',ids), true); }
const COMP_NAMES={edge:'Microsoft Edge',store:'Microsoft Store',onedrive:'OneDrive'};
async function doRemoveComp(k){
  if (k==='onedrive' && !(await confirmDialog('Удалить OneDrive?','Файлы, которые лежат только в облаке, станут недоступны на этом ПК. Файлы на диске останутся в папке OneDrive. Продолжить?','Удалить OneDrive'))) return;
  await act('Удаляю '+COMP_NAMES[k]+'…','Запускаю штатный деинсталлятор.', ()=>go('removeComp',k), true); }
async function doInstall(id){ const a=(STATE.apps||[]).find(x=>x.id===id);
  await act('Устанавливаю '+(a?a.name:id)+'…','Скачиваю официальный установщик и ставлю. Обычно пара минут.', ()=>go('install',id)); }
async function doDownloadAll(){ await act('Скачиваю установщики…','В папку «KERNEL Программы» на рабочем столе.', ()=>go('downloadAll')); }
async function doLaunch(id){ const r=await go('launchApp',id); if(r&&r.ok===false){ openOverlay('',''); showResult(r);} }

/* ---- Обновления ---- */
let UPDATE_URL='';
async function checkUpdates(){
  try{
    const v=await go('appVersion'); const e=document.getElementById('ver'); if(e&&v) e.textContent=v;
    const r=await go('checkUpdate');
    if(r && r.available){
      UPDATE_URL=r.url||'';
      document.getElementById('ub-title').textContent='KERNEL '+r.latest+'.';
      document.getElementById('ub-sub').textContent=(r.notes?r.notes+'. ':'')+'У вас '+r.current+'.';
      document.getElementById('updateBar').classList.add('show');
    }
  }catch(e){}
}
function hideUpdate(){ document.getElementById('updateBar').classList.remove('show'); }
function doUpdate(){ if(UPDATE_URL) go('openUrl', UPDATE_URL); }
function openTg(){ go('openUrl','https://t.me/kernel1lab'); }

renderTabs(); renderPage(); checkUpdates();

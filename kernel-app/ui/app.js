/* ================= KERNEL UI ================= */
const I = { // иконки меню (только навигация — в кнопках иконок нет)
  home:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 10.5 12 3l9 7.5M5 9.5V20h14V9.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  rocket:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M5 15c-1.5 1.5-2 5-2 5s3.5-.5 5-2M9 11a5 5 0 0 1 7-7c3 0 4 1 4 4a5 5 0 0 1-7 7l-2 2-2-2 2-2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  bolt:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M13 2 4 14h7l-1 8 9-12h-7z" stroke-linejoin="round"/></svg>',
  broom:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M19 4 9 14M8 13l-4 7 7-4M5 19l2-5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  grid:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3.5" y="3.5" width="7" height="7" rx="1"/><rect x="13.5" y="3.5" width="7" height="7" rx="1"/><rect x="3.5" y="13.5" width="7" height="7" rx="1"/><rect x="13.5" y="13.5" width="7" height="7" rx="1"/></svg>',
  globe:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.5 3 14 0 18M12 3c-3 3.5-3 14 0 18"/></svg>',
  box:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 7.5 12 3l9 4.5v9L12 21 3 16.5z"/><path d="M3 7.5 12 12l9-4.5M12 12v9" stroke-linejoin="round"/></svg>',
  chip:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="6" y="6" width="12" height="12" rx="1.5"/><path d="M9 2v3M15 2v3M9 19v3M15 19v3M2 9h3M2 15h3M19 9h3M19 15h3"/></svg>',
  list:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01" stroke-linecap="round"/></svg>',
};

const TABS = [
  {id:'home', name:'Главная', ic:I.home},
  {id:'boost', name:'Ускорение', ic:I.bolt},
  {id:'fresh', name:'Старт', ic:I.rocket},
  {id:'clean', name:'Очистка', ic:I.broom},
  {id:'uwp', name:'Приложения', ic:I.grid},
  {id:'edge', name:'Edge и Store', ic:I.globe},
  {id:'apps', name:'Программы', ic:I.box},
  {id:'drivers', name:'Драйверы', ic:I.chip},
  {id:'log', name:'Журнал', ic:I.list},
];

/* ---- мост к Go (или мок для превью) ---- */
async function go(name, ...args){
  if (typeof window[name] === 'function') return await window[name](...args);
  return (typeof MOCK!=='undefined' && MOCK[name]) ? MOCK[name](...args) : null;
}

let STATE = {tab:'home', uwp:[], tweaks:[], clean:[]};
const esc = s => String(s??'').replace(/[&<>"]/g, c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
const plural = (n,a,b,c) => { const m=n%10, h=n%100; return m===1&&h!==11?a:(m>=2&&m<=4&&(h<12||h>14)?b:c); };

/* ================= КАРКАС ================= */
function renderTabs(){
  const bad = STATE.fpsBad||0;
  document.getElementById('tabs').innerHTML = TABS.map(t=>
    `<div class="tab ${t.id===STATE.tab?'active':''}" data-tab="${t.id}" title="${t.name}">${t.ic}<span>${t.name}</span>${t.id==='home'&&bad?`<span class="cnt">${bad}</span>`:''}</div>`
  ).join('');
  document.querySelectorAll('.tab').forEach(el=>el.onclick=()=>switchTab(el.dataset.tab));
}
function switchTab(id){ STATE.tab=id; renderTabs(); renderPage(); document.getElementById('content').scrollTop=0; }

const LOADING = { clean:'Считаю мусор…', uwp:'Загружаю список приложений…', fresh:'Читаю настройки…', drivers:'Опрашиваю устройства…', home:'Читаю сведения о системе…', boost:'Проверяю, что уже применено…', apps:'Ищу установленные программы…', edge:'Проверяю Edge и Store…', log:'' };
const loader = msg => `<div class="loader"><span class="sp"></span>${msg}</div>`;

async function renderPage(){
  const c = document.getElementById('content');
  const tab = STATE.tab;
  c.innerHTML = '<div class="page">'+(LOADING[tab]?loader(LOADING[tab]):'')+'</div>';
  const p = c.firstChild;
  const r = {home:renderHome, fresh:renderFresh, boost:renderBoost, clean:renderClean, uwp:renderUwp, edge:renderEdge, apps:renderApps, drivers:renderDrivers, log:renderLog}[tab];
  if (r) await r(p);
}
const head = (h,p) => `<div class="page-head"><h1>${h}</h1>${p?`<p>${p}</p>`:''}</div>`;
const sec = (title, n, right, body) => `<div class="sec"><div class="sec-h"><h2>${title}</h2>${n!==''&&n!=null?`<span class="n">${n}</span>`:''}${right?`<span class="r">${right}</span>`:''}</div>${body}</div>`;
const sw = (attr, checked) => `<label class="switch"><input type="checkbox" ${attr} ${checked?'checked':''}><i></i></label>`;

/* ================= ГЛАВНАЯ ================= */
async function renderHome(p){
  const [s, bal] = await Promise.all([go('sysInfo'), go('balance')]);
  const b = bal||{};
  const balTxt = {gpu:'упор в видеокарту', cpu:'упор в процессор', balanced:'связка сбалансирована'}[b.kind];
  p.innerHTML = `
  <div class="home-top">
    <div class="lead">
      <h1>Найдём, что отнимает FPS,<br>и <em>исправим</em>.</h1>
      <p>KERNEL проверяет то, что реально влияет на кадры: память, монитор, питание, VBS, драйвер. Ниже — что нашлось на этом компьютере. Кнопка применяет безопасный набор настроек из «Ускорения»; каждую можно откатить.</p>
      <button class="btn primary lg" onclick="runBoostAll()">Настроить автоматически</button>
      <div class="hint">Перед изменениями создаётся точка восстановления Windows.</div>
    </div>
    <dl class="kv">
      <div><dt>Процессор</dt><dd>${esc(s.cpu)}</dd></div>
      <div><dt>Видеокарта</dt><dd>${esc(s.gpu).replace(/ \+ /g,'<br>')}</dd></div>
      <div><dt>Память</dt><dd>${esc(s.ram)}</dd></div>
      <div><dt>Windows</dt><dd>${esc(s.os)} ${esc(s.build)}</dd></div>
      ${balTxt?`<div class="bal"><b>${balTxt[0].toUpperCase()+balTxt.slice(1)}.</b> ${esc(b.verdict)}</div>`:''}
    </dl>
  </div>
  <div id="fps">${sec('Проверка FPS','','',loader('Проверяю память, экран, питание и драйвер…'))}</div>
  <div class="tg-home">
    <span class="tg-ic"><svg viewBox="0 0 24 24" fill="currentColor"><path d="M21.9 4.3 18.6 19.8c-.2 1.1-.9 1.4-1.8.9l-5-3.7-2.4 2.3c-.3.3-.5.5-1 .5l.4-5.1 9.3-8.4c.4-.4-.1-.6-.6-.2L5.9 13.3l-5-1.6c-1.1-.3-1.1-1.1.2-1.6L20.6 2.6c.9-.3 1.7.2 1.3 1.7z"/></svg></span>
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
  const mark = {bad:'✕', warn:'!', ok:'✓', info:'–'};
  const summary = bad
    ? `<span class="summary bad">${plural(bad,'Найдена','Найдено','Найдено')} <b>${bad}</b> ${plural(bad,'проблема','проблемы','проблем')}</span>`
    : `<span class="summary ok"><b>Всё в порядке</b></span>`;
  el.innerHTML = sec('Проверка FPS', '', summary+` · <a class="link" onclick="renderFps(true)">проверить снова</a>`,
    list.map(c=>`
    <div class="row ck ${c.status}">
      <span class="mark">${mark[c.status]||'–'}</span>
      <div class="body">
        <div class="t"><span class="name">${esc(c.title)}</span></div>
        ${c.hint?`<div class="desc">${esc(c.hint)}</div>`:''}
      </div>
      <div class="side">
        <span class="val">${esc(c.value)}</span>
        ${c.fix?`<button class="btn ${c.status==='bad'?'primary':''} sm" onclick="fixCheck('${c.fix}')">${esc(c.fixTxt||'Исправить')}</button>`:''}
      </div>
    </div>`).join(''));
}

const XMP_HELP = 'Перезагрузите ПК и зайдите в BIOS (обычно клавиша Delete или F2 при включении). Найдите пункт XMP (Intel) или EXPO / DOCP (AMD) — чаще всего он на первой странице или в разделе Ai Tweaker / Extreme Tweaker / OC. Выберите «Profile 1», сохраните (F10) и перезагрузитесь. Если после этого ПК не стартует — BIOS сам вернёт старые настройки через пару попыток.';

async function fixCheck(fix){
  if (fix.startsWith('tab:')) return switchTab(fix.slice(4));
  if (fix==='help:xmp') { openOverlay('Как включить XMP / EXPO',''); return showResult({ok:true, msg:XMP_HELP}, 'Как включить XMP / EXPO'); }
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
    'Постоянные настройки Windows. Включённый переключатель — пункт будет применён, выключенный у применённого — откачен. Ничего не меняется, пока вы не нажмёте «Применить».') + `
  <div class="toolbar">
    <button class="btn primary" id="applyBtn" onclick="applyBoost()">Применить</button>
    <button class="btn quiet" onclick="revertTweaks()">Откатить всё</button>
    <span class="aside" id="procCount"></span>
  </div>
  ${groups.map(g=>{ const items=tw.filter(t=>t.group===g);
    return sec(g, items.filter(t=>t.applied).length+' / '+items.length, '', items.map(tweakRow).join('')); }).join('')}`;
  p.querySelectorAll('[data-tw]').forEach(el=>el.onchange=boostDirty);
  boostDirty();
  go('procCount').then(n=>{ const e=document.getElementById('procCount'); if(e&&n) e.innerHTML='процессов сейчас: <b>'+n+'</b>'; });
  refreshVbsStatus();
}
function tweakRow(t){
  const vbs = t.vbs ? `
    <div class="vbs-line">Сейчас: <span class="mono" id="vbs-status">проверяю…</span>
      <a class="link" onclick="toggleDetails('${t.id}',this)">Подробнее</a>
      <a class="link" onclick="doVbsRevert()">Вернуть как было</a></div>
    <div class="details" id="det-${t.id}" style="display:none">${esc(t.details).replace(/\n/g,'<br>')}</div>` : '';
  return `<div class="row" data-row="${t.id}">
    <div class="body">
      <div class="t"><span class="name">${esc(t.name)}</span>
        ${t.applied?'<span class="meta on">применено</span>':''}
        ${t.reboot?'<span class="meta">после перезагрузки</span>':''}</div>
      <div class="desc">${esc(t.desc)}</div>${vbs}
    </div>
    <div class="side">${sw(`data-tw="${t.id}"`, t.applied || (t.on && !STATE.boostTouched))}</div>
  </div>`;
}
function boostChanges(){
  const apply=[], revert=[];
  document.querySelectorAll('[data-tw]').forEach(el=>{
    const t = STATE.tweaks.find(x=>x.id===el.dataset.tw); if(!t) return;
    if (el.checked && !t.applied) apply.push(t.id);
    if (!el.checked && t.applied) revert.push(t.id);
    el.closest('.row').classList.toggle('changed', el.checked!==!!t.applied);
  });
  return {apply, revert};
}
function boostDirty(){
  const {apply, revert} = boostChanges(), n = apply.length+revert.length, b = document.getElementById('applyBtn');
  if (!b) return;
  b.disabled = !n;
  b.textContent = n ? `Применить (${n})` : 'Всё применено';
}
async function applyBoost(){
  const {apply, revert} = boostChanges();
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
    'Это ослабит защиту Windows от вредоносных драйверов и некоторых атак. Перестанут работать WSL2, Hyper-V, Windows Sandbox и Android-эмуляторы на базе Hyper-V. Нужна перезагрузка. Вернуть можно в «Ускорении» — «Вернуть как было».',
    'Отключить VBS');
}
function toggleDetails(id,a){
  const d=document.getElementById('det-'+id); if(!d) return;
  const show=d.style.display==='none'; d.style.display=show?'block':'none';
  if(a) a.textContent=show?'Скрыть':'Подробнее';
}
async function refreshVbsStatus(){
  const el=document.getElementById('vbs-status'); if(!el) return;
  try{ const s=await go('vbsStatus'); el.textContent=(s&&s.text)||'—'; }catch(e){ el.textContent='—'; }
}
async function doVbsRevert(){ await act('Возвращаю VBS…','Восстанавливаю исходное состояние.', ()=>go('vbsRevert'), true); }

/* ================= СТАРТ ================= */
async function renderFresh(p){
  const items = await go('freshList') || [];
  p.innerHTML = head('Старт: свежая Windows',
    'Моя базовая настройка после переустановки: убрать рекламу из Пуска, мусорные значки и неудобные мелочи. «Применить» включает отмеченные пункты и выключает снятые. Проводник перезапустится.') + `
  <div class="toolbar">
    <button class="btn primary" onclick="doFreshAll()">Сделать всё</button>
    <button class="btn" onclick="doFreshSelected()">Применить</button>
    <button class="btn quiet" onclick="doWallpaper()" title="wallpaper.jpg рядом с KERNEL.exe, а если его нет — стандартные обои Windows">Поставить обои</button>
  </div>
  ${sec('Настройки', items.filter(f=>f.applied).length+' / '+items.length, '', items.map(f=>`
    <div class="row">
      <div class="body"><div class="t"><span class="name">${esc(f.name)}</span>${f.applied?'<span class="meta on">применено</span>':''}</div>
        <div class="desc">${esc(f.desc)}</div></div>
      <div class="side">${sw(`data-fr="${f.id}"`, f.on)}</div>
    </div>`).join(''))}`;
}

/* ================= ОЧИСТКА ================= */
async function renderClean(p){
  const items = await go('cleanScan') || []; STATE.clean=items;
  const total = items.reduce((a,b)=>a+b.bytes,0);
  p.innerHTML = head('Очистка', 'Временные файлы, кэши и журналы, которые Windows и программы пересоздадут сами. Удаляются безвозвратно.') + `
  <div class="toolbar">
    <button class="btn primary" onclick="runClean()">Очистить отмеченное</button>
    <span class="aside">найдено: <b>${fmtSize(total)}</b></span>
  </div>
  ${sec('Авто-очистка','','',`<div class="row">
    <div class="body"><div class="t"><span class="name">Чистить временные файлы раз в неделю</span><span class="meta" id="ac-state"></span></div>
      <div class="desc">Задача в планировщике Windows: по воскресеньям в 12:00 KERNEL сам очистит папки TEMP, без окна. Выключение удаляет задачу.</div></div>
    <div class="side">${sw('id="ac" onchange="doToggleAutoClean(this)"', false)}</div></div>`)}
  ${sec('Что удалить', items.length, '', items.map(c=>`
    <div class="row">
      <div class="body"><div class="t"><span class="name">${esc(c.name)}</span></div><div class="desc">${esc(c.desc)}</div></div>
      <div class="side"><span class="val">${fmtSize(c.bytes)}</span>${sw(`data-cl="${c.id}"`, c.on)}</div>
    </div>`).join(''))}`;
  go('autoCleanStatus').then(on=>acShow(!!on));
}
function acShow(on){
  const e=document.getElementById('ac'), s=document.getElementById('ac-state'); if(!e) return;
  e.checked=on; s.textContent=on?'включена':''; s.className='meta'+(on?' on':'');
}
async function doToggleAutoClean(el){
  el.disabled=true; const on = await go('toggleAutoClean'); el.disabled=false; acShow(!!on);
}

/* ================= ПРИЛОЖЕНИЯ (UWP) ================= */
async function renderUwp(p){
  const list = await go('uwpList') || []; STATE.uwp=list;
  const installed = list.filter(a=>a.installed).length;
  p.innerHTML = head('Встроенные приложения', 'Приложения Microsoft, которые идут с Windows. Отмеченные будут удалены, зачёркнутые уже удалены.') + `
  <div class="toolbar">
    <button class="btn primary" onclick="doRemoveUwp()">Удалить отмеченные</button>
    <button class="btn quiet sm" onclick="uwpPreset()">Только мусор</button>
    <button class="btn quiet sm" onclick="uwpAll(true)">Все</button>
    <button class="btn quiet sm" onclick="uwpAll(false)">Ничего</button>
    <span class="aside">выбрано <b id="uwp-sel">0</b> · установлено <b>${installed}</b></span>
  </div>
  <div class="checks">${list.map(a=>`
    <div class="ci ${a.installed?'':'off'} ${a.sel&&a.installed?'sel':''}" data-pkg="${a.id}" ${a.installed?'':'data-dis="1"'}>
      <span class="box"></span><span class="nm">${esc(a.name)}</span>${a.installed?'':'<span class="tag">удалено</span>'}
    </div>`).join('')}
  </div>`;
  p.querySelectorAll('.ci').forEach(el=>{ if(!el.dataset.dis) el.onclick=()=>{el.classList.toggle('sel');updateUwpCount();}; });
  updateUwpCount();
}
function updateUwpCount(){ const e=document.getElementById('uwp-sel'); if(e) e.textContent=document.querySelectorAll('.ci.sel[data-pkg]').length; }
function uwpAll(v){ document.querySelectorAll('.ci[data-pkg]:not([data-dis])').forEach(el=>el.classList.toggle('sel',v)); updateUwpCount(); }
function uwpPreset(){ document.querySelectorAll('.ci[data-pkg]:not([data-dis])').forEach(el=>{
  el.classList.toggle('sel', !!(STATE.uwp.find(a=>a.id===el.dataset.pkg)||{}).junk); }); updateUwpCount(); }

/* ================= EDGE / STORE ================= */
async function renderEdge(p){
  const st = await go('edgeStatus') || {};
  const col = (k, on, name, text, note) => `
    <div class="col">
      <h3>${name}<span class="meta ${on?'':'on'}">${on?'установлен':'удалён'}</span></h3>
      <p>${text}</p>
      <div class="note">${note}</div>
      ${on?`<button class="btn primary" onclick="doRemoveComp('${k}')">Удалить ${name}</button>`:`<button class="btn" disabled>Уже удалён</button>`}
    </div>`;
  p.innerHTML = head('Edge и Store', 'Удаляются их штатными деинсталляторами, статус проверяется после удаления. Перед удалением Edge поставьте другой браузер во вкладке «Программы».') + `
  <div class="cols">
    ${col('edge', st.edge, 'Microsoft Edge', 'Удаляет Edge (деинсталлятор + Appx), отключает его автообновление и блокирует повторную установку через Windows Update.', 'Сначала поставьте другой браузер. Изредка после удаления Windows повторяет попытки обновить Edge — это не ломает систему.')}
    ${col('store', st.store, 'Microsoft Store', 'Удаляет магазин приложений. Программы ставятся через вкладку «Программы».', 'Перестанут обновляться встроенные приложения из магазина.')}
  </div>`;
}

/* ================= ПРОГРАММЫ ================= */
async function renderApps(p){
  const apps = await go('appsList') || []; STATE.apps=apps;
  const row = a=>`
    <div class="app-r">
      <div class="ico" style="background:${a.bg};color:${a.fg}">${esc(a.letter)}</div>
      <div class="body"><div class="nm">${esc(a.name)}</div><div class="ds" title="${esc(a.installed&&a.path?a.path:a.desc)}">${esc(a.installed&&a.path?a.path:a.desc)}</div></div>
      ${a.installed
        ? `<span class="st on">установлено</span><button class="btn sm" onclick="doLaunch('${a.id}')">Открыть</button>`
        : `<span class="st">${a.offline?'скачан':''}</span><button class="btn sm" onclick="doInstall('${a.id}')">Установить</button>`}
    </div>`;
  const n = apps.filter(a=>a.installed).length;
  p.innerHTML = head('Программы', 'Официальные установщики, тихая установка и проверка, что программа встала. Скачанное лежит в папке <b>«KERNEL Программы»</b> на рабочем столе — повторно ставится без интернета.') + `
  <div class="toolbar">
    <button class="btn" onclick="doDownloadAll()">Скачать всё для офлайна</button>
    <span class="aside">установлено <b>${n}</b> из <b>${apps.length}</b></span>
  </div>
  ${sec('Приложения','','',`<div class="apps">${apps.filter(a=>a.cat!=='Браузер').map(row).join('')}</div>`)}
  ${sec('Браузеры','','',`<div class="apps">${apps.filter(a=>a.cat==='Браузер').map(row).join('')}</div>`)}`;
}

/* ================= ДРАЙВЕРЫ ================= */
async function renderDrivers(p){
  if (STATE.drvScan===undefined) { scanDrivers(); return; }
  const d = await go('driverList') || [];
  const scan = STATE.drvScan;
  const nv = scan && scan.nvidia;
  const ageTxt = m => m<0 ? '' : m<1 ? 'свежий' : m<12 ? m+' мес.' : Math.floor(m/12)+' г.'+(m%12?' '+m%12+' мес.':'');
  const list = scan && scan.list || [];
  let found;
  if (scan==='busy') found = loader('Проверяю Windows Update и сервер NVIDIA — обычно до минуты…');
  else if (scan && !scan.ok) found = `<div class="note bad" style="margin-top:12px">${esc(scan.msg||'Поиск не удался.')}</div>`;
  else if (!list.length) found = `<div class="row"><div class="body"><div class="name">Новых драйверов нет</div><div class="desc">Проверены Windows Update${nv?' и сервер NVIDIA':''}.</div></div></div>`;
  else found = `<div class="checks one" style="border-top:0">${list.map(u=>`
      <div class="ci sel" data-drv="${u.id}" onclick="this.classList.toggle('sel');updDrvCount()">
        <span class="box"></span>
        <div><div class="nm">${esc(u.title)}</div><div class="sub">${esc([u.provider,u.date?'от '+u.date:''].filter(Boolean).join(' · '))}</div></div>
      </div>`).join('')}</div>`;
  const devRow = x => {
    let st = '';
    if (nv && x.cls==='display' && /nvidia|geforce|rtx|gtx|quadro/i.test(x.name))
      st = nv.update ? `<span class="meta on">есть ${esc(nv.latest)}</span>` : `<span class="meta">актуально</span>`;
    return `<div class="row"><div class="body"><div class="t"><span class="name">${esc(x.name)}</span>${st}</div>
      <div class="desc">${esc(x.provider||'')}${x.date?' · от '+esc(x.date)+(ageTxt(x.age)?' ('+ageTxt(x.age)+')':''):''}</div></div>
      <div class="side"><span class="val">${esc(x.cur)}</span></div></div>`;
  };
  p.innerHTML = head('Драйверы', 'Для всех устройств — из Windows Update (только подписанные Microsoft), для NVIDIA — последний Game Ready напрямую с серверов NVIDIA. Подпись проверяется перед установкой.') + `
  <div class="toolbar">
    ${list.length?`<button class="btn primary" id="drvInstall" onclick="doUpdateDrivers()">Обновить (${list.length})</button>`:''}
    <button class="btn" onclick="scanDrivers()" ${scan==='busy'?'disabled':''}>Проверить снова</button>
    <button class="btn quiet" onclick="doBackupDrivers()">Резервная копия</button>
  </div>
  ${sec('Обновления', list.length||'', '', found)}
  ${sec('Устройства', d.length, '', d.length?d.map(devRow).join(''):'<div class="row"><div class="desc">Устройства не найдены.</div></div>')}`;
}
function updDrvCount(){ const n=document.querySelectorAll('[data-drv].sel').length, b=document.getElementById('drvInstall');
  if(b){ b.textContent='Обновить ('+n+')'; b.disabled=!n; } }

/* ================= ЖУРНАЛ ================= */
async function renderLog(p){
  const log = await go('logLines') || [];
  p.innerHTML = head('Журнал', 'Всё, что сделал KERNEL. Файл: <span class="mono">%LOCALAPPDATA%\\KERNEL\\journal.log</span>') + `
  <div class="log">${log.map(l=>`<div class="ln"><span class="ts">${esc(l.ts)}</span><span class="lv ${esc(l.lv)}">${esc(l.lv)}</span><span class="msg">${esc(l.msg)}</span></div>`).join('')||'<div class="ln"><span class="msg">Пока пусто.</span></div>'}</div>`;
  const lg=p.querySelector('.log'); if(lg) lg.scrollTop=lg.scrollHeight;
}

/* ================= ВЫПОЛНЕНИЕ ================= */
function fmtSize(b){ if(b>1e9)return (b/1073741824).toFixed(1)+' ГБ'; if(b>1e6)return Math.round(b/1048576)+' МБ'; return Math.round(b/1024)+' КБ'; }

let OV_BUSY=false;
function openOverlay(title, sub){
  OV_BUSY=true;
  const ic=document.getElementById('p-icon'); ic.className='st'; ic.innerHTML='<span class="sp"></span>';
  document.getElementById('p-title').textContent=title;
  document.getElementById('p-cur').textContent=sub||'Не закрывайте KERNEL.';
  document.getElementById('p-ok').style.display='none';
  document.getElementById('overlay').classList.add('show');
}
function showResult(r, title){
  const ok = r && r.ok!==false;
  const ic=document.getElementById('p-icon'); ic.className='st '+(ok?'ok':'err'); ic.textContent=ok?'✓':'✕';
  document.getElementById('p-title').textContent= title || (ok?'Готово':'Не получилось');
  document.getElementById('p-cur').textContent=(r&&r.msg)||(ok?'Подробности — в «Журнале».':'Подробности — в «Журнале».');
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
async function doReboot(){ await go('reboot'); openOverlay('',''); showResult({ok:true,msg:'Компьютер перезагрузится через 20 секунд. Сохраните файлы. Отменить: Win+R → shutdown /a'}, 'Перезагрузка'); }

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
const COMP_NAMES={edge:'Microsoft Edge',store:'Microsoft Store'};
async function doRemoveComp(k){ await act('Удаляю '+COMP_NAMES[k]+'…','Запускаю штатный деинсталлятор.', ()=>go('removeComp',k), true); }
async function doInstall(id){ const a=(STATE.apps||[]).find(x=>x.id===id);
  await act('Устанавливаю '+(a?a.name:id)+'…','Скачиваю официальный установщик и ставлю. Обычно пара минут.', ()=>go('install',id)); }
async function doDownloadAll(){ await act('Скачиваю установщики…','В папку «KERNEL Программы» на рабочем столе.', ()=>go('downloadAll')); }
async function scanDrivers(){ STATE.drvScan='busy'; if(STATE.tab==='drivers') renderPage(); const r=await go('driverScan'); STATE.drvScan=r||{ok:false}; if(STATE.tab==='drivers') renderPage(); }
async function doUpdateDrivers(){ const ids=[...document.querySelectorAll('[data-drv].sel')].map(e=>e.dataset.drv); if(!ids.length) return;
  await act('Обновляю драйверы…','Выбрано: '+ids.length+(ids.some(i=>i.startsWith('nvidia:'))?'. Драйвер NVIDIA весит около 1 ГБ':'')+'. Может занять 5–15 минут, экран может мигнуть.', ()=>go('updateDrivers',ids).then(r=>{ STATE.drvScan=undefined; STATE.fps=null; return r; })); }
async function doBackupDrivers(){ await act('Сохраняю драйверы…','Копирую установленные драйверы через DISM, обычно до минуты.', ()=>go('backupDrivers')); }
async function doLaunch(id){ const r=await go('launchApp',id); if(r&&r.ok===false){ openOverlay('',''); showResult(r);} }
async function doFreshAll(){ await act('Настраиваю Windows…','Проводник перезапустится.', async()=>{ const list=await go('freshList')||[]; return go('freshApply', list.map(f=>f.id)); }); }
async function doFreshSelected(){ const ids=[...document.querySelectorAll('[data-fr]:checked')].map(e=>e.dataset.fr); if(!ids.length) return; await act('Применяю…', '', ()=>go('freshApply',ids)); }
async function doWallpaper(){ await act('Ставлю фон…','', ()=>go('setWallpaper','')); }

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

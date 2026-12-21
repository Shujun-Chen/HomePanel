interface HTTPInfo { port: number; scheme: string; status: number; title?: string; server?: string; hint?: string }
interface UPnPInfo { friendlyName?: string; manufacturer?: string; modelName?: string; modelDesc?: string; serial?: string; location?: string }
interface Device {
  ip: string; mac: string; vendor: string; randomMac: boolean; hostname?: string;
  type: string; category: string; tags?: string[]; online: boolean; ports?: number[];
  miio?: boolean; miioId?: string; http?: HTTPInfo; ssdp?: string[]; upnp?: UPnPInfo;
  mdns?: string[]; note?: string; firstSeen?: string; lastSeen?: string; lastOnline?: string;
}
interface Summary { total: number; online: number; xiaomi: number; miio: number; categories: Record<string, number>; scanSeconds: number }
interface MdnsService { service: string; instance: string; host?: string; ip?: string; port?: number; txt?: string }
interface ScanResult {
  time: string; interface: string; localIp: string; subnet: string; gateway: string; gatewayMac?: string;
  devices: Device[]; mdns?: MdnsService[]; summary: Summary; notes?: string[]; error?: string;
}

type ChipKey = 'all' | 'xiaomi' | 'camera' | 'network' | 'home' | 'appliance' | 'apple' | 'personal' | 'local' | 'other';

const CHIPS: { key: ChipKey; label: string; test: (d: Device) => boolean }[] = [
  { key: 'all', label: '全部', test: () => true },
  { key: 'xiaomi', label: '小米 · 米家', test: (d) => d.category.includes('小米') || !!d.miio },
  { key: 'camera', label: '摄像头候选', test: (d) => (d.tags || []).some((t) => t.includes('摄像头')) },
  { key: 'network', label: '网络设备', test: (d) => d.category === '网络设备' },
  { key: 'home', label: '智能家居', test: (d) => d.category === '智能家居' },
  { key: 'appliance', label: '家电 · 游戏', test: (d) => d.category === '家电' || d.category === '游戏' },
  { key: 'apple', label: 'Apple', test: (d) => d.category === 'Apple / 个人设备' },
  { key: 'personal', label: '个人设备', test: (d) => d.category.startsWith('个人设备') },
  { key: 'local', label: '本机', test: (d) => d.category === '本机' },
  { key: 'other', label: '其他', test: (d) => d.category === '其他' },
];

const state: { data: ScanResult | null; filter: ChipKey; query: string; scanning: boolean; error: string } = {
  data: null, filter: 'all', query: '', scanning: false, error: '',
};

const app = document.getElementById('app') as HTMLElement;
const toastEl = document.getElementById('toast') as HTMLElement;

function esc(s: unknown): string {
  return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c] as string));
}

function toast(msg: string, isErr = false) {
  toastEl.textContent = msg;
  toastEl.className = 'toast show' + (isErr ? ' err' : '');
  window.setTimeout(() => { toastEl.className = 'toast'; }, 3200);
}

function catClass(d: Device): string {
  if ((d.tags || []).some((t) => t.includes('摄像头'))) return 'cat-camera';
  switch (d.category) {
    case '小米·米家': return 'cat-xiaomi';
    case '网络设备': return 'cat-network';
    case '智能家居': return 'cat-home';
    case 'Apple / 个人设备': return 'cat-apple';
    case '个人设备（随机 MAC）': return 'cat-personal';
    case '本机': return 'cat-local';
    case '家电': return 'cat-appliance';
    case '游戏': return 'cat-game';
    default: return 'cat-other';
  }
}

function catLabel(d: Device): string {
  if ((d.tags || []).some((t) => t.includes('摄像头'))) return '摄像头候选';
  switch (d.category) {
    case 'Apple / 个人设备': return 'Apple';
    case '个人设备（随机 MAC）': return '个人设备';
    default: return d.category;
  }
}

function hasPetkit(d: Device): boolean {
  return (d.tags || []).some((t) => t.includes('小佩')) || /petkit|小佩/i.test(d.vendor + ' ' + d.type);
}

function isFocus(d: Device): boolean {
  return d.category.includes('小米') || !!d.miio || (d.tags || []).some((t) => t.includes('摄像头')) || hasPetkit(d);
}

function matches(d: Device, q: string): boolean {
  if (!q) return true;
  const hay = [d.ip, d.mac, d.vendor, d.type, d.hostname, d.category, ...(d.tags || []), ...(d.ports || []).map(String),
    d.miioId || '', d.http?.title || '', d.http?.hint || '', d.upnp?.friendlyName || '', d.upnp?.modelName || '', ...(d.mdns || [])].join(' ').toLowerCase();
  return q.split(/\s+/).every((w) => hay.includes(w));
}

function cardHtml(d: Device, focus = false): string {
  const tags = d.tags || [];
  const kv: string[] = [];
  if (d.mac) kv.push(`<dt>MAC</dt><dd>${esc(d.mac)}</dd>`);
  if (d.hostname) kv.push(`<dt>主机名</dt><dd>${esc(d.hostname)}</dd>`);
  if (d.ports && d.ports.length) kv.push(`<dt>开放端口</dt><dd>${d.ports.map((p) => `<span class="port">${p}</span>`).join('')}</dd>`);
  if (d.miio) kv.push(`<dt>miio</dt><dd><span class="miio">设备 ID ${esc(d.miioId)} · UDP 54321 应答</span></dd>`);
  if (d.online && d.firstSeen) kv.push(`<dt>首次发现</dt><dd>${esc(d.firstSeen)}</dd>`);
  if (!d.online && d.lastOnline) kv.push(`<dt>最近在线</dt><dd>${esc(d.lastOnline)}</dd>`);

  const extra: string[] = [];
  if (d.http) {
    const bits = [`HTTP ${d.http.status} · 端口 ${d.http.port}`];
    if (d.http.title) bits.push(d.http.title);
    if (d.http.hint && d.http.hint !== d.http.title) bits.push(d.http.hint);
    extra.push(`<div class="row"><span class="k">网页</span><span class="v">${esc(bits.join(' · '))}</span></div>`);
  }
  if (d.upnp) {
    const bits = [d.upnp.friendlyName, d.upnp.manufacturer, d.upnp.modelName, d.upnp.modelDesc].filter(Boolean);
    if (bits.length) extra.push(`<div class="row"><span class="k">UPnP</span><span class="v">${esc(bits.join(' · '))}</span></div>`);
  }
  if (d.ssdp && d.ssdp.length) {
    const ss = d.ssdp.filter((s) => !s.startsWith('uuid:')).slice(0, 3);
    const more = d.ssdp.length > ss.length ? ` 等 ${d.ssdp.length} 项` : '';
    if (ss.length) extra.push(`<div class="row"><span class="k">SSDP</span><span class="v">${esc(ss.join(', ') + more)}</span></div>`);
  }
  if (d.mdns && d.mdns.length) extra.push(`<div class="row"><span class="k">mDNS</span><span class="v">${esc(d.mdns.join(' ; '))}</span></div>`);

  return `
  <article class="card ${catClass(d)} ${focus ? 'focus' : ''}">
    <div class="card-head">
      <span class="badge">${esc(catLabel(d))}</span>
      ${d.online ? '<span class="status on"><span class="dot"></span>在线</span>' : '<span class="status off"><span class="dot"></span>离线</span>'}
    </div>
    <div class="ip-row"><span class="ip">${esc(d.ip)}</span></div>
    <div class="type">${esc(d.type)}</div>
    <div class="vendor">${esc(d.vendor || '厂商未知')}${d.randomMac && !d.vendor.includes('随机 MAC') ? ' · 本地管理地址' : ''}</div>
    <dl class="kv">${kv.join('')}</dl>
    ${tags.length ? `<div class="tags">${tags.map((t) => `<span class="tag ${t.includes('小佩') ? 'pet' : (t.includes('小米') || t.includes('摄像头') || t === '网关' || t === 'miio') ? 'hot' : ''}">${esc(t)}</span>`).join('')}</div>` : ''}
    ${extra.length ? `<div class="extra">${extra.join('')}</div>` : ''}
  </article>`;
}

function petkitPendingHtml(): string {
  return `
  <article class="card cat-camera petkit-pending">
    <div class="card-head">
      <span class="badge">小佩 · 待确认</span>
      <span class="status off"><span class="dot"></span>未识别</span>
    </div>
    <div class="ip-row"><span class="ip">— —</span></div>
    <div class="type">小佩喂食器（Petkit）本次扫描未能确认是哪一台</div>
    <div class="vendor">小佩设备使用通用 Wi-Fi 模块，MAC 厂商不在 OUI 里体现；它只主动外连小佩云端，不开放局域网端口。</div>
    <p>确认办法：打开 Petkit App → 设备 → 设置 / 关于设备，查看型号（如 D4 / Fresh Element Solo、YumShare 等）与 MAC 或 IP，再到路由器后台的设备列表里对一下。把型号告诉我，就能判断该走云端 API 还是本地接管。</p>
  </article>`;
}

function filteredDevices(): Device[] {
  const data = state.data;
  if (!data) return [];
  const q = state.query.trim().toLowerCase();
  const chip = CHIPS.find((c) => c.key === state.filter) || CHIPS[0];
  return data.devices.filter((d) => chip.test(d) && matches(d, q));
}

function gridAreaHtml(): string {
  const data = state.data;
  if (!data) return '';
  const list = filteredDevices();
  const parts: string[] = [];
  if (state.filter === 'all' && !state.query.trim()) {
    const focus = data.devices.filter(isFocus);
    if (focus.length || !data.devices.some(hasPetkit)) {
      parts.push(`<div class="section-title"><span class="bar"></span>重点关注<span class="sub">小米 / 米家设备、miio 协议设备、摄像头候选与小佩喂食器</span></div>`);
      parts.push(`<div class="grid">${focus.map((d) => cardHtml(d, true)).join('')}${data.devices.some(hasPetkit) ? '' : petkitPendingHtml()}</div>`);
    }
  }
  parts.push(`<div class="section-title"><span class="bar"></span>${state.filter === 'all' ? '全部设备' : esc(CHIPS.find((c) => c.key === state.filter)?.label || '设备')}<span class="sub">${list.length} 台</span></div>`);
  parts.push(list.length ? `<div class="grid">${list.map((d) => cardHtml(d)).join('')}</div>` : '<div class="empty">没有匹配的设备，换个筛选或搜索词试试。</div>');
  return parts.join('');
}

function chipCount(key: ChipKey): number {
  const data = state.data;
  if (!data) return 0;
  const chip = CHIPS.find((c) => c.key === key)!;
  return data.devices.filter(chip.test).length;
}

function renderShell() {
  const data = state.data;
  if (!data) {
    app.innerHTML = `<div class="empty">${state.error ? '扫描失败：' + esc(state.error) : '正在加载设备清单…'}</div>`;
    return;
  }
  const s = data.summary;
  const camCount = data.devices.filter((d) => (d.tags || []).some((t) => t.includes('摄像头'))).length;
  const netCount = data.devices.filter((d) => d.category === '网络设备').length;
  const chips = CHIPS.filter((c) => c.key === 'all' || chipCount(c.key) > 0);
  const scanLabel = state.scanning ? '<span class="spinner"></span>扫描中…' : '重新扫描';
  const notes = (data.notes || []).map((n) => `<li>${esc(n)}</li>`).join('');
  app.innerHTML = `
  <header class="top">
    <div class="brand">
      <h1><span class="dot-live"></span>家庭设备清单</h1>
      <p>只读局域网面板 · 网段 <span class="fig">${esc(data.subnet)}</span> · 本机 <span class="fig">${esc(data.localIp)}</span>（${esc(data.interface)}）· 网关 <span class="fig">${esc(data.gateway)}</span></p>
    </div>
    <div class="actions">
      <div class="scan-time">上次扫描 <b>${esc(data.time)}</b><br>用时 ${s.scanSeconds.toFixed(1)} 秒</div>
      <a class="btn" href="/api/state" target="_blank" rel="noopener" title="下载当前扫描的完整 JSON">导出 JSON</a>
      <button id="scanBtn" class="primary" ${state.scanning ? 'disabled' : ''}>${scanLabel}</button>
    </div>
  </header>
  <section class="stats">
    <div class="stat blue"><div class="num">${s.total}</div><div class="lbl">发现设备</div></div>
    <div class="stat green"><div class="num">${s.online}</div><div class="lbl">在线（ICMP 应答）</div></div>
    <div class="stat orange"><div class="num">${s.xiaomi}</div><div class="lbl">小米 · 米家</div></div>
    <div class="stat purple"><div class="num">${s.miio}</div><div class="lbl">miio 协议应答</div></div>
    <div class="stat pink"><div class="num">${camCount}</div><div class="lbl">摄像头候选</div></div>
    <div class="stat cyan"><div class="num">${netCount}</div><div class="lbl">网络设备</div></div>
  </section>
  <div class="notice">
    <span class="ico">i</span>
    <div>只读探测：ARP 表、ICMP ping、常见 TCP 端口连通性、miio 发现握手（UDP 54321）、SSDP/UPnP 与 mDNS。不登录任何设备、不猜密码、不携带摄像头画面；设备信息只留在这台 Mac 上。</div>
  </div>
  <div class="toolbar">
    <div class="chips" id="chips">
      ${chips.map((c) => `<button class="chip ${state.filter === c.key ? 'active' : ''}" data-filter="${c.key}">${esc(c.label)}<span class="cnt">${chipCount(c.key)}</span></button>`).join('')}
    </div>
    <div class="search">
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>
      <input id="q" type="search" placeholder="搜索 IP / MAC / 厂商 / 型号" value="${esc(state.query)}" />
    </div>
  </div>
  <div id="grid-area">${gridAreaHtml()}</div>
  <details class="next">
    <summary><span class="chev">›</span>两类重点设备的接入路径（速览）</summary>
    <div class="next-body">
      <div class="next-item"><h4>小米摄像头 · 取画面<span class="verdict v-need">需账号</span></h4><p>主流米家摄像头不开放 RTSP / ONVIF、也不支持 HomeKit；可行路线是 go2rtc 原生小米源（cs2/miss 协议），在 go2rtc 里用小米账号登录拿 did / model，再由本机转成 RTSP 供面板取快照。每次连接需联网取密钥，视频走局域网。</p></div>
      <div class="next-item"><h4>小米其他设备 · 状态<span class="verdict v-need">需 token</span></h4><p>本次发现 ${s.miio} 台 miio 协议设备（UDP 54321）。读取状态需要设备 token：可在米家账号里取，或走官方 Home Assistant 米家集成（OAuth 登录，但该集成没有摄像头实体）。</p></div>
      <div class="next-item"><h4>小佩喂食器 · 记录<span class="verdict v-yes">可行</span></h4><p>没有官方开放 API。社区路线是登录小佩云端接口（中国区 api.petkit.cn/6/，账号为手机号，需另开子账号做家庭共享），读取喂食记录、余粮、异常；也可用 Petkit Local 本地接管，但仅限 D4 等特定固件，风险高。</p></div>
      <div class="next-item"><h4>面板下一步<span class="verdict v-yes">可继续</span></h4><p>在当前只读清单上增加：定时巡检 + 上下线通知、设备在线时长曲线；确认型号后再接小佩喂食日志与小米摄像头定时快照墙。</p></div>
    </div>
  </details>
  <div class="footnotes">
    <b>说明</b>
    <ul>${notes}
      <li>分类是依据 OUI 厂商、端口、协议应答与 HTTP 标题做的<strong>推测</strong>，“待确认”表示需要在米家 / 小佩 App 或路由器后台核对型号。</li>
      <li>面板仅监听本机回环地址 127.0.0.1；首次 / 最近发现时间保存在 data/seen.json。</li>
    </ul>
  </div>`;
  bind();
}

function bind() {
  const btn = document.getElementById('scanBtn') as HTMLButtonElement | null;
  if (btn) btn.onclick = () => { void rescan(); };
  const chips = document.getElementById('chips');
  if (chips) {
    chips.addEventListener('click', (e) => {
      const t = (e.target as HTMLElement).closest('.chip') as HTMLElement | null;
      if (!t) return;
      state.filter = (t.dataset.filter as ChipKey) || 'all';
      renderShell();
    });
  }
  const q = document.getElementById('q') as HTMLInputElement | null;
  if (q) {
    q.addEventListener('input', () => {
      state.query = q.value;
      const ga = document.getElementById('grid-area');
      if (ga) ga.innerHTML = gridAreaHtml();
    });
  }
}

async function loadState() {
  try {
    const r = await fetch('/api/state', { cache: 'no-store' });
    if (!r.ok) throw new Error('HTTP ' + r.status);
    const data = (await r.json()) as ScanResult;
    if (data.error) throw new Error(data.error);
    state.data = data;
    state.error = '';
  } catch (e) {
    state.error = (e as Error).message;
  }
  renderShell();
}

async function rescan() {
  if (state.scanning) return;
  state.scanning = true;
  renderShell();
  try {
    const r = await fetch('/api/scan', { method: 'POST', cache: 'no-store' });
    if (!r.ok) throw new Error('HTTP ' + r.status);
    const data = (await r.json()) as ScanResult;
    if (data.error) throw new Error(data.error);
    state.data = data;
    state.error = '';
    toast(`扫描完成：${data.summary.total} 台设备，在线 ${data.summary.online} 台`);
  } catch (e) {
    toast('扫描失败：' + (e as Error).message, true);
  }
  state.scanning = false;
  renderShell();
}

void loadState();

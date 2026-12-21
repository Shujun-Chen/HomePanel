var o=[{key:"all",label:"全部",test:()=>!0},{key:"xiaomi",label:"小米 · 米家",test:(s)=>s.category.includes("小米")||!!s.miio},{key:"camera",label:"摄像头候选",test:(s)=>(s.tags||[]).some((t)=>t.includes("摄像头"))},{key:"network",label:"网络设备",test:(s)=>s.category==="网络设备"},{key:"home",label:"智能家居",test:(s)=>s.category==="智能家居"},{key:"appliance",label:"家电 · 游戏",test:(s)=>s.category==="家电"||s.category==="游戏"},{key:"apple",label:"Apple",test:(s)=>s.category==="Apple / 个人设备"},{key:"personal",label:"个人设备",test:(s)=>s.category.startsWith("个人设备")},{key:"local",label:"本机",test:(s)=>s.category==="本机"},{key:"other",label:"其他",test:(s)=>s.category==="其他"}],n={data:null,filter:"all",query:"",scanning:!1,error:""},m=document.getElementById("app"),u=document.getElementById("toast");function a(s){return String(s??"").replace(/[&<>"']/g,(t)=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"})[t])}function g(s,t=!1){u.textContent=s,u.className="toast show"+(t?" err":""),window.setTimeout(()=>{u.className="toast"},3200)}function $(s){if((s.tags||[]).some((t)=>t.includes("摄像头")))return"cat-camera";switch(s.category){case"小米·米家":return"cat-xiaomi";case"网络设备":return"cat-network";case"智能家居":return"cat-home";case"Apple / 个人设备":return"cat-apple";case"个人设备（随机 MAC）":return"cat-personal";case"本机":return"cat-local";case"家电":return"cat-appliance";case"游戏":return"cat-game";default:return"cat-other"}}function k(s){if((s.tags||[]).some((t)=>t.includes("摄像头")))return"摄像头候选";switch(s.category){case"Apple / 个人设备":return"Apple";case"个人设备（随机 MAC）":return"个人设备";default:return s.category}}function v(s){return(s.tags||[]).some((t)=>t.includes("小佩"))||/petkit|小佩/i.test(s.vendor+" "+s.type)}function P(s){return s.category.includes("小米")||!!s.miio||(s.tags||[]).some((t)=>t.includes("摄像头"))||v(s)}function w(s,t){if(!t)return!0;let r=[s.ip,s.mac,s.vendor,s.type,s.hostname,s.category,...s.tags||[],...(s.ports||[]).map(String),s.miioId||"",s.http?.title||"",s.http?.hint||"",s.upnp?.friendlyName||"",s.upnp?.modelName||"",...s.mdns||[]].join(" ").toLowerCase();return t.split(/\s+/).every((e)=>r.includes(e))}function h(s,t=!1){let r=s.tags||[],e=[];if(s.mac)e.push(`<dt>MAC</dt><dd>${a(s.mac)}</dd>`);if(s.hostname)e.push(`<dt>主机名</dt><dd>${a(s.hostname)}</dd>`);if(s.ports&&s.ports.length)e.push(`<dt>开放端口</dt><dd>${s.ports.map((i)=>`<span class="port">${i}</span>`).join("")}</dd>`);if(s.miio)e.push(`<dt>miio</dt><dd><span class="miio">设备 ID ${a(s.miioId)} · UDP 54321 应答</span></dd>`);if(s.online&&s.firstSeen)e.push(`<dt>首次发现</dt><dd>${a(s.firstSeen)}</dd>`);if(!s.online&&s.lastOnline)e.push(`<dt>最近在线</dt><dd>${a(s.lastOnline)}</dd>`);let l=[];if(s.http){let i=[`HTTP ${s.http.status} · 端口 ${s.http.port}`];if(s.http.title)i.push(s.http.title);if(s.http.hint&&s.http.hint!==s.http.title)i.push(s.http.hint);l.push(`<div class="row"><span class="k">网页</span><span class="v">${a(i.join(" · "))}</span></div>`)}if(s.upnp){let i=[s.upnp.friendlyName,s.upnp.manufacturer,s.upnp.modelName,s.upnp.modelDesc].filter(Boolean);if(i.length)l.push(`<div class="row"><span class="k">UPnP</span><span class="v">${a(i.join(" · "))}</span></div>`)}if(s.ssdp&&s.ssdp.length){let i=s.ssdp.filter((c)=>!c.startsWith("uuid:")).slice(0,3),d=s.ssdp.length>i.length?` 等 ${s.ssdp.length} 项`:"";if(i.length)l.push(`<div class="row"><span class="k">SSDP</span><span class="v">${a(i.join(", ")+d)}</span></div>`)}if(s.mdns&&s.mdns.length)l.push(`<div class="row"><span class="k">mDNS</span><span class="v">${a(s.mdns.join(" ; "))}</span></div>`);return`
  <article class="card ${$(s)} ${t?"focus":""}">
    <div class="card-head">
      <span class="badge">${a(k(s))}</span>
      ${s.online?'<span class="status on"><span class="dot"></span>在线</span>':'<span class="status off"><span class="dot"></span>离线</span>'}
    </div>
    <div class="ip-row"><span class="ip">${a(s.ip)}</span></div>
    <div class="type">${a(s.type)}</div>
    <div class="vendor">${a(s.vendor||"厂商未知")}${s.randomMac&&!s.vendor.includes("随机 MAC")?" · 本地管理地址":""}</div>
    <dl class="kv">${e.join("")}</dl>
    ${r.length?`<div class="tags">${r.map((i)=>`<span class="tag ${i.includes("小佩")?"pet":i.includes("小米")||i.includes("摄像头")||i==="网关"||i==="miio"?"hot":""}">${a(i)}</span>`).join("")}</div>`:""}
    ${l.length?`<div class="extra">${l.join("")}</div>`:""}
  </article>`}function S(){return`
  <article class="card cat-camera petkit-pending">
    <div class="card-head">
      <span class="badge">小佩 · 待确认</span>
      <span class="status off"><span class="dot"></span>未识别</span>
    </div>
    <div class="ip-row"><span class="ip">— —</span></div>
    <div class="type">小佩喂食器（Petkit）本次扫描未能确认是哪一台</div>
    <div class="vendor">小佩设备使用通用 Wi-Fi 模块，MAC 厂商不在 OUI 里体现；它只主动外连小佩云端，不开放局域网端口。</div>
    <p>确认办法：打开 Petkit App → 设备 → 设置 / 关于设备，查看型号（如 D4 / Fresh Element Solo、YumShare 等）与 MAC 或 IP，再到路由器后台的设备列表里对一下。把型号告诉我，就能判断该走云端 API 还是本地接管。</p>
  </article>`}function I(){let s=n.data;if(!s)return[];let t=n.query.trim().toLowerCase(),r=o.find((e)=>e.key===n.filter)||o[0];return s.devices.filter((e)=>r.test(e)&&w(e,t))}function y(){let s=n.data;if(!s)return"";let t=I(),r=[];if(n.filter==="all"&&!n.query.trim()){let e=s.devices.filter(P);if(e.length||!s.devices.some(v))r.push('<div class="section-title"><span class="bar"></span>重点关注<span class="sub">小米 / 米家设备、miio 协议设备、摄像头候选与小佩喂食器</span></div>'),r.push(`<div class="grid">${e.map((l)=>h(l,!0)).join("")}${s.devices.some(v)?"":S()}</div>`)}return r.push(`<div class="section-title"><span class="bar"></span>${n.filter==="all"?"全部设备":a(o.find((e)=>e.key===n.filter)?.label||"设备")}<span class="sub">${t.length} 台</span></div>`),r.push(t.length?`<div class="grid">${t.map((e)=>h(e)).join("")}</div>`:'<div class="empty">没有匹配的设备，换个筛选或搜索词试试。</div>'),r.join("")}function f(s){let t=n.data;if(!t)return 0;let r=o.find((e)=>e.key===s);return t.devices.filter(r.test).length}function p(){let s=n.data;if(!s){m.innerHTML=`<div class="empty">${n.error?"扫描失败："+a(n.error):"正在加载设备清单…"}</div>`;return}let t=s.summary,r=s.devices.filter((c)=>(c.tags||[]).some((b)=>b.includes("摄像头"))).length,e=s.devices.filter((c)=>c.category==="网络设备").length,l=o.filter((c)=>c.key==="all"||f(c.key)>0),i=n.scanning?'<span class="spinner"></span>扫描中…':"重新扫描",d=(s.notes||[]).map((c)=>`<li>${a(c)}</li>`).join("");m.innerHTML=`
  <header class="top">
    <div class="brand">
      <h1><span class="dot-live"></span>家庭设备清单</h1>
      <p>只读局域网面板 · 网段 <span class="fig">${a(s.subnet)}</span> · 本机 <span class="fig">${a(s.localIp)}</span>（${a(s.interface)}）· 网关 <span class="fig">${a(s.gateway)}</span></p>
    </div>
    <div class="actions">
      <div class="scan-time">上次扫描 <b>${a(s.time)}</b><br>用时 ${t.scanSeconds.toFixed(1)} 秒</div>
      <a class="btn" href="/api/state" target="_blank" rel="noopener" title="下载当前扫描的完整 JSON">导出 JSON</a>
      <button id="scanBtn" class="primary" ${n.scanning?"disabled":""}>${i}</button>
    </div>
  </header>
  <section class="stats">
    <div class="stat blue"><div class="num">${t.total}</div><div class="lbl">发现设备</div></div>
    <div class="stat green"><div class="num">${t.online}</div><div class="lbl">在线（ICMP 应答）</div></div>
    <div class="stat orange"><div class="num">${t.xiaomi}</div><div class="lbl">小米 · 米家</div></div>
    <div class="stat purple"><div class="num">${t.miio}</div><div class="lbl">miio 协议应答</div></div>
    <div class="stat pink"><div class="num">${r}</div><div class="lbl">摄像头候选</div></div>
    <div class="stat cyan"><div class="num">${e}</div><div class="lbl">网络设备</div></div>
  </section>
  <div class="notice">
    <span class="ico">i</span>
    <div>只读探测：ARP 表、ICMP ping、常见 TCP 端口连通性、miio 发现握手（UDP 54321）、SSDP/UPnP 与 mDNS。不登录任何设备、不猜密码、不携带摄像头画面；设备信息只留在这台 Mac 上。</div>
  </div>
  <div class="toolbar">
    <div class="chips" id="chips">
      ${l.map((c)=>`<button class="chip ${n.filter===c.key?"active":""}" data-filter="${c.key}">${a(c.label)}<span class="cnt">${f(c.key)}</span></button>`).join("")}
    </div>
    <div class="search">
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>
      <input id="q" type="search" placeholder="搜索 IP / MAC / 厂商 / 型号" value="${a(n.query)}" />
    </div>
  </div>
  <div id="grid-area">${y()}</div>
  <details class="next">
    <summary><span class="chev">›</span>两类重点设备的接入路径（速览）</summary>
    <div class="next-body">
      <div class="next-item"><h4>小米摄像头 · 取画面<span class="verdict v-need">需账号</span></h4><p>主流米家摄像头不开放 RTSP / ONVIF、也不支持 HomeKit；可行路线是 go2rtc 原生小米源（cs2/miss 协议），在 go2rtc 里用小米账号登录拿 did / model，再由本机转成 RTSP 供面板取快照。每次连接需联网取密钥，视频走局域网。</p></div>
      <div class="next-item"><h4>小米其他设备 · 状态<span class="verdict v-need">需 token</span></h4><p>本次发现 ${t.miio} 台 miio 协议设备（UDP 54321）。读取状态需要设备 token：可在米家账号里取，或走官方 Home Assistant 米家集成（OAuth 登录，但该集成没有摄像头实体）。</p></div>
      <div class="next-item"><h4>小佩喂食器 · 记录<span class="verdict v-yes">可行</span></h4><p>没有官方开放 API。社区路线是登录小佩云端接口（中国区 api.petkit.cn/6/，账号为手机号，需另开子账号做家庭共享），读取喂食记录、余粮、异常；也可用 Petkit Local 本地接管，但仅限 D4 等特定固件，风险高。</p></div>
      <div class="next-item"><h4>面板下一步<span class="verdict v-yes">可继续</span></h4><p>在当前只读清单上增加：定时巡检 + 上下线通知、设备在线时长曲线；确认型号后再接小佩喂食日志与小米摄像头定时快照墙。</p></div>
    </div>
  </details>
  <div class="footnotes">
    <b>说明</b>
    <ul>${d}
      <li>分类是依据 OUI 厂商、端口、协议应答与 HTTP 标题做的<strong>推测</strong>，“待确认”表示需要在米家 / 小佩 App 或路由器后台核对型号。</li>
      <li>面板仅监听本机回环地址 127.0.0.1；首次 / 最近发现时间保存在 data/seen.json。</li>
    </ul>
  </div>`,T()}function T(){let s=document.getElementById("scanBtn");if(s)s.onclick=()=>{M()};let t=document.getElementById("chips");if(t)t.addEventListener("click",(e)=>{let l=e.target.closest(".chip");if(!l)return;n.filter=l.dataset.filter||"all",p()});let r=document.getElementById("q");if(r)r.addEventListener("input",()=>{n.query=r.value;let e=document.getElementById("grid-area");if(e)e.innerHTML=y()})}async function C(){try{let s=await fetch("/api/state",{cache:"no-store"});if(!s.ok)throw Error("HTTP "+s.status);let t=await s.json();if(t.error)throw Error(t.error);n.data=t,n.error=""}catch(s){n.error=s.message}p()}async function M(){if(n.scanning)return;n.scanning=!0,p();try{let s=await fetch("/api/scan",{method:"POST",cache:"no-store"});if(!s.ok)throw Error("HTTP "+s.status);let t=await s.json();if(t.error)throw Error(t.error);n.data=t,n.error="",g(`扫描完成：${t.summary.total} 台设备，在线 ${t.summary.online} 台`)}catch(s){g("扫描失败："+s.message,!0)}n.scanning=!1,p()}C();

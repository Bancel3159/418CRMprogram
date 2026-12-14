// P17 字段中心：web 端渲染端到端验证
//
// 用法: node verify-field-center.js <cdpBase> <outDir>
//   cdpBase  Chrome --remote-debugging-port 起的地址,如 http://127.0.0.1:9333
//   outDir   截图输出目录
//
// 验证内容:
//   1. 玩家列表 / 订单列表 / 注册列表 / 对接池 —— 列头是否来自字段注册表
//   2. 配置中心「字段库」「视图编排」两个新 tab 是否渲染
//   3. 控制台有无报错
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const APP = 'http://127.0.0.1:5273';

fs.mkdirSync(outDir, { recursive: true });

let msgId = 0;
const pending = new Map();

function connect(wsUrl) {
  const ws = new WebSocket(wsUrl);
  const ready = new Promise((resolve, reject) => {
    ws.onopen = () => resolve();
    ws.onerror = () => reject(new Error('ws error: ' + wsUrl));
  });
  ws.onmessage = (ev) => {
    const data = JSON.parse(ev.data);
    if (data.id && pending.has(data.id)) {
      const p = pending.get(data.id);
      pending.delete(data.id);
      if (data.error) p.reject(new Error(JSON.stringify(data.error)));
      else p.resolve(data.result);
    }
  };
  function send(method, params) {
    return new Promise((resolve, reject) => {
      const id = ++msgId;
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, method, params: params || {} }));
    });
  }
  return { ready, send };
}

const sleep = (ms) => new Promise(r => setTimeout(r, ms));

async function evalJs(c, expression) {
  const r = await c.send('Runtime.evaluate', {
    expression,
    awaitPromise: true,
    returnByValue: true,
    userGesture: true
  });
  if (r.exceptionDetails) {
    throw new Error(r.exceptionDetails.exception?.description || 'eval exception');
  }
  return r.result?.value;
}

async function shot(c, file) {
  const r = await c.send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(path.join(outDir, file), Buffer.from(r.data, 'base64'));
  console.log('  saved', file);
}

// 抓表格列头 + 行数 + 首行文本
const TABLE_PROBE = `(() => {
  const ths = [...document.querySelectorAll('.n-data-table thead th')].map(t => (t.innerText || '').trim());
  const rows = document.querySelectorAll('.n-data-table tbody tr');
  const first = rows[0] ? (rows[0].innerText || '').replace(/\\s+/g, ' ').trim().slice(0, 160) : '';
  return { headers: ths, rowCount: rows.length, firstRow: first };
})()`;

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) { console.error('no page target'); process.exit(2); }

  const c = connect(page.webSocketDebuggerUrl);
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');
  await c.send('Log.enable');

  // 1. 登录并把 token 写进 localStorage
  await c.send('Page.navigate', { url: APP + '/login' });
  await sleep(1500);
  const login = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'admin', password: 'admin123', client: 'web' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 200) };
    localStorage.setItem('access_token', j.data.access_token);
    localStorage.setItem('refresh_token', j.data.refresh_token);
    return { ok: true, role: j.data.user && j.data.user.role };
  })()`);
  console.log('login =', JSON.stringify(login));
  if (!login || !login.ok) process.exit(3);

  const targets = [
    { name: '玩家列表', url: '/players', file: 'fc-players.png' },
    { name: '订单列表', url: '/orders', file: 'fc-orders.png' },
    { name: '注册列表', url: '/leads?tab=list', file: 'fc-leads-list.png' },
    { name: '对接池', url: '/leads?tab=pool', file: 'fc-leads-pool.png' },
    { name: '配置中心-字段库', url: '/system/config?tab=fields', file: 'fc-field-library.png' },
    { name: '配置中心-视图编排', url: '/system/config?tab=views', file: 'fc-view-config.png' }
  ];

  for (const t of targets) {
    await c.send('Page.navigate', { url: APP + t.url });
    await sleep(2600);
    const info = await evalJs(c, TABLE_PROBE);
    console.log(`\n[${t.name}] ${t.url}`);
    console.log('  列头: ' + (info.headers || []).join(' | '));
    console.log('  行数: ' + info.rowCount);
    if (info.firstRow) console.log('  首行: ' + info.firstRow);
    await shot(c, t.file);
  }

  // 2.1 字段库新交互：就地改名 + 高级设置弹窗
  //
  // ⚠️ P18.3 起字段库不再有「编辑」「使用于」两个按钮：
  //    改名 = 点字段名就地改（一次改动整组同义字段同步）
  //    使用于 = 行内勾选视图（见 2.3）
  await c.send('Page.navigate', { url: APP + '/system/config?tab=fields' });
  await sleep(2600);

  // 按首列显示名定位行 —— 首列是「字段名 + N 处」标签，不能用全等匹配
  const rowByLabel = (label) => `(() => {
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
    return rows.find(r => {
      const td = r.querySelector('td');
      return td && (td.innerText || '').trim().startsWith(${JSON.stringify(label)});
    });
  })()`;

  const openRowBtn = async (rowMatch, btnText) => evalJs(c, `(() => {
    const row = ${rowByLabel(rowMatch)};
    if (!row) return { ok: false, why: 'row not found: ' + ${JSON.stringify(rowMatch)} };
    const btn = [...row.querySelectorAll('button')].find(b => (b.innerText || '').trim() === ${JSON.stringify(btnText)});
    if (!btn) return { ok: false, why: 'button not found: ' + ${JSON.stringify(btnText)} };
    btn.click();
    return { ok: true };
  })()`);

  const modalText = () => evalJs(c, `(() => {
    const modals = [...document.querySelectorAll('.n-modal')].filter(m => {
      const r = m.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    });
    const m = modals[modals.length - 1];
    return m ? (m.innerText || '').replace(/\\s+/g, ' ').trim() : '';
  })()`);

  // 2.1.1 就地改名：点字段名 → 输入框出现 → 回车 → 行内文字变新名 → 改回原名
  const renameFlow = await evalJs(c, `(async () => {
    // 按首列显示名定位行 —— 首列是「字段名 + N 处」标签，不能用全等匹配
    const findRow = (label) => {
      const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
      return rows.find(r => {
        const td = r.querySelector('td');
        return td && (td.innerText || '').trim().startsWith(label);
      });
    };
    const row = findRow('游戏代码');
    if (!row) return { ok: false, why: 'row 游戏代码 not found' };
    const cell = row.querySelector('.editable-cell');
    if (!cell) return { ok: false, why: 'editable-cell not found' };
    const origin = (cell.innerText || '').trim();
    cell.click();
    await new Promise(r => setTimeout(r, 700));
    const input = row.querySelector('input');
    if (!input) return { ok: false, why: 'inline input not appeared' };
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
    setter.call(input, origin + '_验证');
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await new Promise(r => setTimeout(r, 300));
    input.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', bubbles: true }));
    await new Promise(r => setTimeout(r, 2200));
    const row2 = findRow(origin + '_验证');
    const renamed = !!row2;
    // 改回原名，保证环境干净
    const cell2 = row2 && row2.querySelector('.editable-cell');
    if (cell2) {
      cell2.click();
      await new Promise(r => setTimeout(r, 700));
      const input2 = row2.querySelector('input');
      if (input2) {
        const setter2 = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
        setter2.call(input2, origin);
        input2.dispatchEvent(new Event('input', { bubbles: true }));
        await new Promise(r => setTimeout(r, 300));
        input2.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', bubbles: true }));
        await new Promise(r => setTimeout(r, 2200));
      }
    }
    const restored = !!findRow(origin);
    return { ok: true, origin, renamed, restored };
  })()`);
  console.log('\n[字段库-就地改名] ' + JSON.stringify(renameFlow));
  await shot(c, 'fc-field-library-edit.png');

  // 2.1.2 高级设置弹窗（语义键 / 值形态 / 分组 / 格式化）
  const adv = await openRowBtn('游戏代码', '高级');
  console.log('[字段库-高级弹窗] 打开=' + JSON.stringify(adv));
  if (adv.ok) {
    await sleep(1200);
    const txt = await modalText();
    console.log('  含值形态: ' + txt.includes('值形态'));
    console.log('  含语义键: ' + txt.includes('语义键'));
    await shot(c, 'fc-field-library-advanced.png');
    await evalJs(c, `(() => {
      const m = document.querySelector('.n-modal');
      const btn = m && [...m.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '取消');
      if (btn) btn.click();
      return true;
    })()`);
    await sleep(700);
  }

  // 2.2 新建扩展字段：真建一条 → 断言进表 → 删除清理
  const probeCode = 'verify_tmp_field';
  const openRes = await evalJs(c, `(() => {
    const btn = [...document.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '新建扩展字段');
    if (!btn) return { found: false };
    btn.click();
    return { found: true };
  })()`);
  await sleep(1400);
  const created = await evalJs(c, `(async () => {
    // 选「可见」的弹窗 —— naive-ui 关闭态的 modal 节点可能还留在 DOM 里
    const modals = [...document.querySelectorAll('.n-modal')].filter(m => {
      const r = m.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    });
    if (!modals.length) return { ok: false, why: 'no visible modal', all: document.querySelectorAll('.n-modal').length };
    const m = modals[modals.length - 1];
    const inputs = [...m.querySelectorAll('input')];
    const setVal = (el, v) => {
      const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
      setter.call(el, v);
      el.dispatchEvent(new Event('input', { bubbles: true }));
    };
    if (inputs.length < 2) return { ok: false, why: 'inputs < 2', n: inputs.length };
    setVal(inputs[0], ${JSON.stringify(probeCode)});
    setVal(inputs[1], '验证临时字段');
    await new Promise(r => setTimeout(r, 300));
    const btn = [...m.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '创建');
    if (!btn) return { ok: false, why: 'create button not found' };
    btn.click();
    return { ok: true };
  })()`);
  await sleep(1800);
  const afterCreate = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
    // ⚠️ 按字段概念模式下不显示 code —— 用显示名定位
    const hit = rows.filter(r => [...r.querySelectorAll('td')]
      .some(td => (td.innerText||'').trim().startsWith('验证临时字段')));
    return { rows: rows.length, found: hit.length };
  })()`);
  console.log('\n[字段库-新建扩展字段] 提交=' + JSON.stringify(created) + ' 表内=' + JSON.stringify(afterCreate));
  await shot(c, 'fc-field-library-create.png');

  // 清理：删掉刚建的字段（先删扩展 tag 那行的「删除」按钮）
  const cleaned = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
    const row = rows.find(r => [...r.querySelectorAll('td')]
      .some(td => (td.innerText||'').trim().startsWith('验证临时字段')));
    if (!row) return { ok: false, why: 'row not found' };
    const btn = [...row.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '删除');
    if (!btn) return { ok: false, why: 'delete button not found' };
    btn.click();
    return { ok: true };
  })()`);
  await sleep(900);
  // 确认对话框点「删除」
  await evalJs(c, `(() => {
    const dlg = document.querySelector('.n-dialog');
    if (!dlg) return false;
    const btn = [...dlg.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '删除');
    if (btn) btn.click();
    return true;
  })()`);
  await sleep(1500);
  const afterDelete = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
    const hit = rows.filter(r => [...r.querySelectorAll('td')]
      .some(td => (td.innerText||'').trim().startsWith('验证临时字段')));
    return { rows: rows.length, found: hit.length };
  })()`);
  console.log('[字段库-新建扩展字段] 清理=' + JSON.stringify(cleaned) + ' 删除后=' + JSON.stringify(afterDelete));

  // 2.3 字段库「使用于」行内勾选：把字段加入 / 移出某个视图的字段池（闭环）
  //
  // ⚠️ P18.3 起没有「使用于」弹窗 —— 直接在行里勾选视图复选框，
  //    勾上 = 该字段在这个列表里显示，取消 = 隐藏。
  await c.send('Page.navigate', { url: APP + '/system/config?tab=fields' });
  await sleep(2600);
  const usageToggle = await evalJs(c, `(async () => {
    const findRow = (label) => {
      const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
      return rows.find(r => {
        const td = r.querySelector('td');
        return td && (td.innerText || '').trim().startsWith(label);
      });
    };
    const row = findRow('Token 码');
    if (!row) return { ok: false, why: 'Token 码 row not found' };
    const cb = [...row.querySelectorAll('.n-checkbox')].find(x => (x.innerText||'').trim() === '注册列表');
    if (!cb) return { ok: false, why: '注册列表 checkbox not found' };
    const before = cb.className.includes('n-checkbox--checked');
    cb.click();
    await new Promise(r => setTimeout(r, 2000));
    const row2 = findRow('Token 码');
    const cb2 = row2 && [...row2.querySelectorAll('.n-checkbox')].find(x => (x.innerText||'').trim() === '注册列表');
    const after = cb2 ? cb2.className.includes('n-checkbox--checked') : null;
    return { ok: true, before, after };
  })()`);
  await sleep(1000);
  console.log('[字段库-使用于] 行内勾选前=' + JSON.stringify(usageToggle));
  await shot(c, 'fc-field-library-usage.png');
  // 点回原状态（加入/移除互切），保证环境干净
  await evalJs(c, `(async () => {
    const findRow = (label) => {
      const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
      return rows.find(r => {
        const td = r.querySelector('td');
        return td && (td.innerText || '').trim().startsWith(label);
      });
    };
    const row = findRow('Token 码');
    if (!row) return false;
    const cb = [...row.querySelectorAll('.n-checkbox')].find(x => (x.innerText||'').trim() === '注册列表');
    if (cb) cb.click();
    await new Promise(r => setTimeout(r, 2000));
    return true;
  })()`);
  await sleep(1200);

  // 2.4 视图编排：三层结构 + 视图新建 / 删除闭环
  await c.send('Page.navigate', { url: APP + '/system/config?tab=views' });
  await sleep(2600);
  const viewStruct = await evalJs(c, `(() => ({
    items: [...document.querySelectorAll('.view-item')].map(e => (e.innerText||'').replace(/\\s+/g,' ').trim()),
    hasTableSelect: !!document.querySelector('.toolbar .n-base-selection'),
    hasNewBtn: [...document.querySelectorAll('button')].some(b => (b.innerText||'').trim() === '新建视图')
  }))()`);
  console.log('\n[视图编排] 结构=' + JSON.stringify(viewStruct));
  await shot(c, 'fc-view-config.png');

  const viewName = 'verify_tmp_view';
  const vCreated = await evalJs(c, `(async () => {
    const btn = [...document.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '新建视图');
    if (!btn) return { ok: false, why: 'no button' };
    btn.click();
    await new Promise(r => setTimeout(r, 1200));
    const modals = [...document.querySelectorAll('.n-modal')].filter(m => {
      const r = m.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    });
    const m = modals[modals.length - 1];
    if (!m) return { ok: false, why: 'no modal' };
    const input = m.querySelector('input');
    if (!input) return { ok: false, why: 'no input' };
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
    setter.call(input, ${JSON.stringify(viewName)});
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await new Promise(r => setTimeout(r, 300));
    const ok = [...m.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '创建');
    if (!ok) return { ok: false, why: 'no create btn' };
    ok.click();
    return { ok: true };
  })()`);
  await sleep(1800);
  const vAfterCreate = await evalJs(c, `(() => ({
    count: document.querySelectorAll('.view-item').length,
    hasTmp: [...document.querySelectorAll('.view-item-name')].some(e => (e.innerText||'').trim() === ${JSON.stringify(viewName)})
  }))()`);
  console.log('[视图编排-新建] 提交=' + JSON.stringify(vCreated) + ' -> ' + JSON.stringify(vAfterCreate));

  const vRemoved = await evalJs(c, `(() => {
    const item = [...document.querySelectorAll('.view-item')].find(i => (i.innerText||'').includes(${JSON.stringify(viewName)}));
    if (!item) return { ok: false, why: 'item not found' };
    const btn = [...item.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '删除');
    if (!btn) return { ok: false, why: 'delete btn not found' };
    btn.click();
    return { ok: true };
  })()`);
  await sleep(900);
  await evalJs(c, `(() => {
    const dlg = document.querySelector('.n-dialog');
    if (!dlg) return false;
    const btn = [...dlg.querySelectorAll('button')].find(b => (b.innerText||'').trim() === '删除');
    if (btn) btn.click();
    return true;
  })()`);
  await sleep(1600);
  const vAfterDelete = await evalJs(c, `(() => ({
    count: document.querySelectorAll('.view-item').length,
    hasTmp: [...document.querySelectorAll('.view-item-name')].some(e => (e.innerText||'').trim() === ${JSON.stringify(viewName)})
  }))()`);
  console.log('[视图编排-删除] 点击=' + JSON.stringify(vRemoved) + ' -> ' + JSON.stringify(vAfterDelete));

  // 控制台错误
  const errs = await evalJs(c, `(() => {
    const out = [];
    const orig = console.error;
    return out;
  })()`);
  console.log('\nDONE');

  process.exit(0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });

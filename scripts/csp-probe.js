// CSP 页面内探针(同源脚本)
// —— 被当成**同源脚本**加载进页面,所以它里面的 eval / 内联脚本 / 内联样式
//    都受页面 CSP 正常约束。
//
// ⚠️ 为什么不能直接用 CDP 的 Runtime.evaluate 测:
//    V8 inspector 放行调试器发起的求值,页面里 `new Function()` **不会被拦**,
//    看起来永远像「CSP 没生效」。要测必须让代码作为**页面自己的脚本**跑起来。
//
// 用法(验证生产 CSP 时):
//   1. copy scripts\csp-probe.js <app>\dist\__csp_probe__.js
//   2. 去掉该端 tauri.conf.json 的 build.devUrl(让应用走 tauri:// 协议)+ cargo build
//      —— 见 AGENTS.md 6.28,dev 模式不套 CSP
//   3. 起 app(带 WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9222)
//   4. node scripts\verify-desktop-csp.js http://127.0.0.1:9222 scripts\.shots --strict
//
// 页面里 <script src="/__csp_probe__.js"></script> 之后读 window.__cspProbe
(function () {
  var r = (window.__cspProbe = window.__cspProbe || {});

  // 1. eval —— 生产策略里 script-src 没有 unsafe-eval,这里必须被拦
  try {
    new Function('return 1')();
    r.evalBlocked = false;
    r.evalErr = '';
  } catch (e) {
    r.evalBlocked = true;
    r.evalErr = String((e && e.message) || e).slice(0, 200);
  }

  // 2. 内联 <script> —— script-src 'self' 时必须被拦
  try {
    window.__cspInlineRan = false;
    var s = document.createElement('script');
    s.textContent = 'window.__cspInlineRan = true;';
    document.head.appendChild(s);
    r.inlineRan = window.__cspInlineRan === true;
  } catch (e) {
    r.inlineRan = 'err:' + e;
  }

  // 3. 内联样式 —— style-src 'unsafe-inline' 时必须生效
  //    (Naive UI 运行时注入的 <style> 全靠这条)
  try {
    var d = document.createElement('div');
    d.setAttribute('style', 'color: rgb(1, 2, 3)');
    document.body.appendChild(d);
    r.attrColor = getComputedStyle(d).color;

    var st = document.createElement('style');
    st.textContent = '.__csp_probe_el { position: absolute; left: 7px; }';
    document.head.appendChild(st);
    var d2 = document.createElement('div');
    d2.className = '__csp_probe_el';
    document.body.appendChild(d2);
    r.styleLeft = getComputedStyle(d2).left;
  } catch (e) {
    r.attrColor = 'err:' + e;
  }

  // 4. blob: 图片 —— 上传截图预览依赖它
  try {
    var canvas = document.createElement('canvas');
    canvas.width = 4;
    canvas.height = 4;
    canvas.getContext('2d').fillRect(0, 0, 4, 4);
    canvas.toBlob(function (b) {
      if (!b) {
        r.blobOk = false;
        r.blobErr = 'toBlob null';
        return;
      }
      var url = URL.createObjectURL(b);
      var img = new Image();
      img.onload = function () {
        r.blobOk = true;
        r.blobErr = '';
        URL.revokeObjectURL(url);
      };
      img.onerror = function () {
        r.blobOk = false;
        r.blobErr = 'img error';
      };
      img.src = url;
    }, 'image/png');
  } catch (e) {
    r.blobOk = false;
    r.blobErr = String((e && e.message) || e);
  }

  r.loaded = true;
})();

(function () {
  'use strict';
  var root = document.getElementById('mac-player');
  if (!root) return;
  var video = document.getElementById('mac-video');
  var iframe = document.getElementById('mac-iframe');
  var msg = document.getElementById('mac-msg');

  var rawUrl = (root.getAttribute('data-url') || '').trim();
  var from = root.getAttribute('data-from') || '';
  var parse = (root.getAttribute('data-parse') || '').trim();
  var ps = String(root.getAttribute('data-ps') || '0').trim();
  var parseApi = (root.getAttribute('data-parse-api') || '/api/v1/parse').trim();
  var poster = root.getAttribute('data-poster') || '';

  function showMsg(t) { if (msg) { msg.textContent = t; msg.style.display = 'flex'; } }
  function hideMsg() { if (msg) msg.style.display = 'none'; }

  function looksDirectMedia(url) {
    url = String(url || '').toLowerCase();
    return /\.(m3u8|mp4|webm|mkv|mov|flv|mpd|ts)(\?.*)?$/.test(url) || /^blob:/.test(url);
  }

  function clear() {
    if (video) {
      video.style.display = 'none';
      try { video.pause(); } catch (e) {}
      video.removeAttribute('src');
      try { video.load(); } catch (e) {}
      if (video._hls) { try { video._hls.destroy(); } catch (e) {} video._hls = null; }
    }
    if (iframe) {
      iframe.style.display = 'none';
      iframe.removeAttribute('src');
    }
  }

  function playVideo(url) {
    clear();
    hideMsg();
    video.style.display = 'block';
    if (poster) video.poster = poster;
    var lower = String(url || '').toLowerCase();
    if (lower.indexOf('.m3u8') > -1) {
      if (window.Hls && window.Hls.isSupported()) {
        var hls = new window.Hls();
        hls.loadSource(url);
        hls.attachMedia(video);
        video._hls = hls;
      } else {
        video.src = url;
      }
    } else {
      video.src = url;
    }
    var p = video.play();
    if (p && p.catch) p.catch(function () {});
  }

  function playIframe(url) {
    clear();
    hideMsg();
    iframe.style.display = 'block';
    iframe.src = url;
  }

  function joinParse(parseUrl, targetUrl) {
    var p = String(parseUrl || '');
    var u = String(targetUrl || '');
    if (!p) return u;
    if (p.indexOf('__URL__') > -1) return p.replace('__URL__', encodeURIComponent(u));
    if (/[?&](url|jx|u|api)=\s*$/i.test(p) || /[?&]$/.test(p)) return p + encodeURIComponent(u);
    if (p.indexOf('?') > -1) return p + '&url=' + encodeURIComponent(u);
    return p + '?url=' + encodeURIComponent(u);
  }

  function playResolved(url) {
    if (!url) { showMsg('无可用播放地址'); return; }
    if (looksDirectMedia(url)) { playVideo(url); return; }
    // Non-media URL: use iframe (direct or parsed page).
    playIframe(url);
  }

  function resolveViaBackend(url, cb) {
    if (!url) { cb(''); return; }
    var api = parseApi + (parseApi.indexOf('?') > -1 ? '&' : '?') +
      'url=' + encodeURIComponent(url) + '&from=' + encodeURIComponent(from);
    try {
      fetch(api, { headers: { 'X-Requested-With': 'XMLHttpRequest' } })
        .then(function (r) { return r.json(); })
        .then(function (j) {
          if (j && (j.code === 200 || j.code === 1 || j.code === 0) && j.url) { cb(j.url); return; }
          cb('');
        })
        .catch(function () { cb(''); });
    } catch (e) { cb(''); }
  }

  if (!rawUrl) { showMsg('无可用播放地址'); return; }
  showMsg('加载中...');

  // 解析状态关闭：直连播放
  if (ps !== '1') {
    playResolved(rawUrl);
    return;
  }

  // 解析状态开启：使用解析接口地址
  if (parse) {
    // 如果解析接口返回的是可直接嵌入的解析页，直接 iframe；也支持后端解析后拿媒体地址。
    resolveViaBackend(rawUrl, function (backendUrl) {
      if (backendUrl && looksDirectMedia(backendUrl)) {
        playResolved(backendUrl);
        return;
      }
      playIframe(joinParse(parse, rawUrl));
    });
    return;
  }

  // 未配置解析接口时，回退后端解析接口
  resolveViaBackend(rawUrl, function (backendUrl) {
    playResolved(backendUrl || rawUrl);
  });
})();

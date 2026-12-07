(function () {
  'use strict';
  var root = document.getElementById('mac-player');
  if (!root) return;
  var video = document.getElementById('mac-video');
  var iframe = document.getElementById('mac-iframe');
  var msg = document.getElementById('mac-msg');

  var rawUrl = root.getAttribute('data-url') || '';
  var from = root.getAttribute('data-from') || '';
  var parse = root.getAttribute('data-parse') || '';
  var ps = root.getAttribute('data-ps') || '0';
  var parseApi = root.getAttribute('data-parse-api') || '/api/v1/parse';
  var poster = root.getAttribute('data-poster') || '';

  function showMsg(t) { if (msg) { msg.textContent = t; msg.style.display = 'flex'; } }
  function hideMsg() { if (msg) msg.style.display = 'none'; }

  function looksDirectMedia(url) {
    url = String(url || '').toLowerCase();
    return /\.(m3u8|mp4|webm|mkv|mov|flv|mpd|ts)(\?.*)?$/.test(url);
  }
  function looksIframe(url) {
    url = String(url || '');
    return /^\s*<iframe/i.test(url) || /^https?:\/\//i.test(url) && !looksDirectMedia(url) && (url.indexOf('.php') > -1 || url.indexOf('jiexi') > -1);
  }

  function clear() {
    video.style.display = 'none';
    iframe.style.display = 'none';
    iframe.removeAttribute('src');
    video.pause();
    video.removeAttribute('src');
    if (video._hls) { try { video._hls.destroy(); } catch (e) {} video._hls = null; }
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
      } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
        video.src = url;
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

  function play(url) {
    if (!url) { showMsg('无可用播放地址'); return; }
    if (looksDirectMedia(url)) { playVideo(url); return; }
    // external jiexi / iframe source
    if (ps === '1' && parse) {
      // already attempted backend parse; fall back to external parse page
      playIframe(parse + (/[&#]/.test(url) ? encodeURIComponent(url) : url));
      return;
    }
    if (looksIframe(url)) { playIframe(url); return; }
    playIframe(url);
  }

  // 对接后端播放器解析接口
  function resolveViaBackend(url, cb) {
    if (!url) { cb(''); return; }
    if (looksDirectMedia(url) && ps !== '1') { cb(url); return; }
    var api = parseApi + (parseApi.indexOf('?') > -1 ? '&' : '?') +
      'url=' + encodeURIComponent(url) + '&from=' + encodeURIComponent(from);
    try {
      fetch(api, { headers: { 'X-Requested-With': 'XMLHttpRequest' } })
        .then(function (r) { return r.json(); })
        .then(function (j) {
          if (j && (j.code === 200 || j.code === 1 || j.code === 0) && j.url) { cb(j.url); return; }
          cb(url);
        })
        .catch(function () { cb(url); });
    } catch (e) { cb(url); }
  }

  if (!rawUrl) { showMsg('无可用播放地址'); return; }
  showMsg('加载中...');
  resolveViaBackend(rawUrl, function (resolved) { play(resolved || rawUrl); });
})();

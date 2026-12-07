(function () {
  'use strict';
  var root = document.getElementById('mac-player');
  if (!root) return;
  var video = document.getElementById('mac-video');
  var iframe = document.getElementById('mac-iframe');
  var msg = document.getElementById('mac-msg');
  var modeWrap = document.getElementById('mac-mode');

  var rawUrl = (root.getAttribute('data-url') || '').trim();
  var from = root.getAttribute('data-from') || '';
  var parse = (root.getAttribute('data-parse') || '').trim();
  var ps = String(root.getAttribute('data-ps') || '0').trim();
  var parseApi = (root.getAttribute('data-parse-api') || '/api/v1/parse').trim();
  var poster = root.getAttribute('data-poster') || '';
  var mode = (localStorage.getItem('mac_play_mode') || (ps === '1' ? 'parse' : 'parse')).trim();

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
    if (iframe) { iframe.style.display = 'none'; iframe.removeAttribute('src'); }
  }
  function playVideo(url) {
    clear(); hideMsg(); video.style.display = 'block';
    if (poster) video.poster = poster;
    video.onerror = function(){ showMsg('播放失败'); };
    var lower = String(url || '').toLowerCase();
    if (lower.indexOf('.m3u8') > -1 && window.Hls && window.Hls.isSupported()) {
      var hls = new window.Hls();
      hls.on(window.Hls.Events.ERROR, function(_, data){ if(data && data.fatal) showMsg('播放失败'); });
      hls.loadSource(url); hls.attachMedia(video); video._hls = hls;
    } else { video.src = url; }
    var p = video.play(); if (p && p.catch) p.catch(function () {});
  }
  function playIframe(url) { clear(); hideMsg(); iframe.style.display = 'block'; iframe.src = url; }
  function joinParse(parseUrl, targetUrl) {
    var p = String(parseUrl || ''), u = String(targetUrl || '');
    if (!p) return u;
    if (p.indexOf('__URL__') > -1) return p.replace('__URL__', encodeURIComponent(u));
    if (/[?&](url|jx|u|api)=\s*$/i.test(p) || /[?&]$/.test(p)) return p + u;
    if (p.indexOf('?') > -1) return p + '&url=' + encodeURIComponent(u);
    return p + '?url=' + encodeURIComponent(u);
  }
  function playResolved(url) {
    if (!url) { showMsg('播放失败'); return; }
    if (looksDirectMedia(url)) { playVideo(url); return; }
    playIframe(url);
  }
  function resolveViaBackend(url, playMode, cb) {
    if (!url) { cb(''); return; }
    var api = parseApi + (parseApi.indexOf('?') > -1 ? '&' : '?') +
      'url=' + encodeURIComponent(url) + '&from=' + encodeURIComponent(from) + '&mode=' + encodeURIComponent(playMode || 'parse');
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
  function setActiveMode() {
    if (!modeWrap) return;
    var btns = modeWrap.querySelectorAll('button[data-mode]');
    for (var i = 0; i < btns.length; i++) {
      var on = btns[i].getAttribute('data-mode') === mode;
      btns[i].style.background = on ? 'rgba(255,255,255,.25)' : 'rgba(0,0,0,.45)';
    }
  }
  function start() {
    if (!rawUrl) { showMsg('播放失败'); return; }
    showMsg('加载中...');
    setActiveMode();

    // 解析状态关闭：直连播放（但用户仍可手动切嗅探）
    if (ps !== '1' && mode !== 'sniff') { playResolved(rawUrl); return; }

    if (mode === 'sniff') {
      // 嗅探模式：优先后端嗅探解析拿直链，失败再 iframe 打开目标/解析页
      resolveViaBackend(rawUrl, 'sniff', function (backendUrl) {
        if (backendUrl && looksDirectMedia(backendUrl)) { playResolved(backendUrl); return; }
        var target = parse ? joinParse(parse, rawUrl) : rawUrl;
        playIframe(target);
      });
      return;
    }

    // 解析模式
    if (parse) {
      resolveViaBackend(rawUrl, 'parse', function (backendUrl) {
        if (backendUrl && looksDirectMedia(backendUrl)) { playResolved(backendUrl); return; }
        playIframe(joinParse(parse, rawUrl));
      });
      return;
    }
    resolveViaBackend(rawUrl, 'parse', function (backendUrl) {
      playResolved(backendUrl || rawUrl);
    });
  }

  if (modeWrap) {
    modeWrap.addEventListener('click', function (e) {
      var btn = e.target && e.target.closest ? e.target.closest('button[data-mode]') : null;
      if (!btn) return;
      mode = btn.getAttribute('data-mode') || 'parse';
      localStorage.setItem('mac_play_mode', mode);
      start();
    });
  }
  start();
})();

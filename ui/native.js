// YTGo dedicated web built-in player (option 1: whole-window carrier).
// The mygo bridge (window.mygo) is injected into every page the app loads.
//
// Native <video>/<audio> carrier: the video-only DASH fMP4/WebM stream in
// <video> and the separate audio stream in <audio>, both cross-origin.
// Native media elements do NOT require CORS (only MSE/canvas do), so the
// raw googlevideo URLs stream straight, no proxy, full quality.
//
// Sync: the video element is the master clock. Audio starts ONLY after the
// first rendered video frame, aligned to (video time + audioDelay). When the
// video stalls buffering, audio is paused so it cannot run ahead; it resumes
// snapped back on the next 'playing'.
//
// Subtitles: WebVTT fetched via PlayerService.GetSubtitleVTT and rendered in a
// custom #subOverlay (letterbox-aware) so font / size / position / color are
// fully user-adjustable (Word-like font picker from PlayerService.GetSystemFonts).
//
// Keys: Space play/pause, Left/Right seek -10/+10s, Up/Down volume ±5, Esc back.
(function () {
  'use strict';

  var video = document.getElementById('shakaVideo');
  var audio = document.getElementById('shakaAudio');
  var statusEl = document.getElementById('status');
  var playBtn = document.getElementById('playBtn');
  var playIco = document.getElementById('playIco');
  var pauseIco = document.getElementById('pauseIco');
  var progressWrap = document.getElementById('progressWrap');
  var progressFill = document.getElementById('progressFill');
  var progressThumb = document.getElementById('progressThumb');
  var bottomEl = document.getElementById('bottom');
  var timeEl = document.getElementById('time');
  var vol = document.getElementById('vol');
  var muteBtn = document.getElementById('muteBtn');
  var volHighIco = document.getElementById('volHighIco');
  var volMuteIco = document.getElementById('volMuteIco');
  var delaySlider = document.getElementById('delaySlider');
  var delayValue = document.getElementById('delayValue');
  var speedBtn = document.getElementById('speedBtn');
  var ccBtn = document.getElementById('ccBtn');
  var subSel = document.getElementById('subSel');
  var fontBtn = document.getElementById('fontBtn');
  var fsBtn = document.getElementById('fsBtn');
  var frame = document.getElementById('frame');
  var subOverlay = document.getElementById('subOverlay');
  var subPanel = document.getElementById('subPanel');
  var fontPickBtn = document.getElementById('fontPickBtn');
  var fontPickCurrent = document.getElementById('fontPickCurrent');
  var fontPickList = document.getElementById('fontPickList');
  var sizeSlider = document.getElementById('sizeSlider');
  var sizeVal = document.getElementById('sizeVal');
  var posSlider = document.getElementById('posSlider');
  var posVal = document.getElementById('posVal');
  var colorRow = document.getElementById('colorRow');
  var colorPick = document.getElementById('colorPick');
  var bgSlider = document.getElementById('bgSlider');
  var bgVal = document.getElementById('bgVal');

  var SPEED_STEPS = [0.5, 0.6, 0.8, 1, 1.25, 1.5, 1.75, 2];
  var speedIdx = SPEED_STEPS.indexOf(1);

  var useAudio = false;
  var audioStarted = false;
  var audioDelay = 0;
  var started = false;

  // subtitle state
  var subCues = [];           // parsed cues of the active track
  var subOn = true;          // CC toggle
  var activeSubKey = '';     // track language key, '' = none, 'dual' = 原文+翻譯
  var lastSingleKey = '';    // last single-track key (fallback when dual unavailable)
  var cueIdx = -1;
  var subStyle = loadStyle();

  function showStatus(msg) { statusEl.textContent = msg; statusEl.style.display = 'block'; }
  function hideStatus() { statusEl.style.display = 'none'; }
  function diag(msg) { try { mygo.call('PlayerService.LogNative', msg); } catch (e) {} }
  function fmt(t) {
    if (!isFinite(t) || t < 0) t = 0;
    var s = Math.floor(t % 60), m = Math.floor(t / 60) % 60, h = Math.floor(t / 3600);
    function p(n) { return n < 10 ? '0' + n : '' + n; }
    return h > 0 ? h + ':' + p(m) + ':' + p(s) : p(m) + ':' + p(s);
  }

  function audioTarget() { return (video.currentTime || 0) + audioDelay; }

  // ---------- playback (master clock = video) ----------
  function startAudioNow() {
    if (!useAudio || audioStarted) return;
    audioStarted = true;
    try { audio.currentTime = audioTarget(); } catch (e) {}
    audio.play().then(function () { diag('audio started at target ' + audioTarget().toFixed(2)); })
      .catch(function (e) { diag('audio play() rejected: ' + e.message); });
  }

  video.addEventListener('playing', function () {
    hideStatus();
    syncPlayIcos();
    startAudioNow();
    if (useAudio && audioStarted && audio.paused && !video.paused) {
      try { audio.currentTime = audioTarget(); } catch (e) {}
      audio.play().catch(function () {});
    }
  });
  video.addEventListener('pause', function () {
    syncPlayIcos();
    if (useAudio && audioStarted && !audio.paused) audio.pause();
  });
  video.addEventListener('waiting', function () {
    if (useAudio && audioStarted && !audio.paused) audio.pause();
  });
  video.addEventListener('play', function () {
    if (useAudio && audioStarted && audio.paused) {
      try { audio.currentTime = audioTarget(); } catch (e) {}
      audio.play().catch(function () {});
    }
  });
  video.addEventListener('error', function () {
    var msg = video.error ? ('code=' + video.error.code) : 'unknown';
    diag('video element error: ' + msg + ' src_len=' + (video.currentSrc || '').length);
    showStatus('影片載入失敗（' + msg + '）');
    if (useAudio) audio.pause();
  });

  function syncPlayIcos() {
    playIco.style.display = video.paused ? 'block' : 'none';
    pauseIco.style.display = video.paused ? 'none' : 'block';
  }

  function togglePlay() {
    if (!started) return;
    if (video.paused) video.play().catch(function (e) { diag('video play() rejected: ' + e.message); showStatus('點「播放」開始'); });
    else video.pause();
  }
  playBtn.addEventListener('click', togglePlay);
  // Click on the video itself toggles play/pause (click = pause, click = play…)
  video.addEventListener('click', function () {
    togglePlay();
    showControls();
  });

  function skip(deltaSec) {
    if (!video.duration) return;
    video.currentTime = Math.max(0, Math.min(video.duration, video.currentTime + deltaSec));
    if (useAudio) { try { audio.currentTime = audioTarget(); } catch (e) {} }
  }
  document.getElementById('skipBack').addEventListener('click', function () { skip(-10); });
  document.getElementById('skipFwd').addEventListener('click', function () { skip(10); });

  function setBothRate() {
    var r = SPEED_STEPS[speedIdx];
    video.playbackRate = r;
    if (useAudio) audio.playbackRate = r;
    speedBtn.textContent = r.toFixed(2).replace(/0$/, '') + 'x';
  }
  speedBtn.addEventListener('click', function () { speedIdx = (speedIdx + 1) % SPEED_STEPS.length; setBothRate(); });

  function setProgress() {
    var d = video.duration || 0;
    var pct = d > 0 ? (video.currentTime / d * 100) : 0;
    progressFill.style.width = pct + '%';
    progressThumb.style.left = pct + '%';
    timeEl.textContent = fmt(video.currentTime) + ' / ' + fmt(d);
  }

  video.addEventListener('timeupdate', function () {
    setProgress();
    if (useAudio && audioStarted && !audio.paused) {
      var drift = video.currentTime + audioDelay - audio.currentTime;
      if (isFinite(drift) && Math.abs(drift) > 1.0) { try { audio.currentTime = audioTarget(); } catch (e) {} }
    }
    renderSubs();
  });

  // scrub: taller hit area + drag-to-seek (press then drag to adjust precisely)
  var scrubbing = false;
  function seekToClientX(clientX) {
    if (!video.duration) return;
    var r = progressWrap.getBoundingClientRect();
    var frac = Math.max(0, Math.min(1, (clientX - r.left) / r.width));
    video.currentTime = video.duration * frac;
    setProgress();
    if (useAudio) { try { audio.currentTime = audioTarget(); } catch (err) {} }
  }
  progressWrap.addEventListener('mousedown', function (e) {
    if (!video.duration || !started) return;
    scrubbing = true;
    progressWrap.classList.add('dragging');
    seekToClientX(e.clientX);
    e.preventDefault();
  });
  document.addEventListener('mousemove', function (e) { if (scrubbing) seekToClientX(e.clientX); });
  document.addEventListener('mouseup', function () {
    if (scrubbing) { scrubbing = false; progressWrap.classList.remove('dragging'); }
  });

  // ---------- volume / mute ----------
  vol.addEventListener('input', function () {
    var v = vol.value / 100;
    video.muted = false; if (useAudio) audio.muted = false;
    video.volume = v; if (useAudio) audio.volume = v;
    showMuteIcon(false);
  });
  function showMuteIcon(m) {
    volHighIco.style.display = m ? 'none' : 'block';
    volMuteIco.style.display = m ? 'block' : 'none';
  }
  function setVolume(v, mute) {
    video.volume = v; if (useAudio) audio.volume = v;
    video.muted = !!mute; if (useAudio) audio.muted = !!mute;
    vol.value = Math.round(v * 100);
    showMuteIcon(!!mute);
  }
  muteBtn.addEventListener('click', function () {
    if (video.muted || (vol.value === '0')) setVolume(vol.value === '0' ? 1 : vol.value / 100, false);
    else setVolume(video.volume, true);
  });

  // ---------- audio delay ----------
  delaySlider.addEventListener('input', function () {
    audioDelay = parseFloat(delaySlider.value) || 0;
    delayValue.textContent = 'A ' + audioDelay.toFixed(1) + 's';
    if (useAudio && audioStarted && !audio.paused) { try { audio.currentTime = audioTarget(); } catch (e) {} }
  });

  // ---------- subtitles: fetch, parse, render ----------
  function parseVTT(text) {
    var cues = [];
    var blocks = text.replace(/\r/g, '').split(/\n\n+/);
    for (var b = 0; b < blocks.length; b++) {
      var lines = blocks[b].split('\n');
      var timingIdx = -1, startT = -1, endT = -1;
      var txtLines = [];
      for (var li = 0; li < lines.length; li++) {
        var L = lines[li];
        if (timingIdx === -1 && L.indexOf('-->') !== -1) {
          timingIdx = li;
          var parts = L.split('-->');
          var left = parts[0].trim().split(/\s+/);
          var right = parts[1].trim().split(/\s+/);
          startT = parseTs(left[left.length - 1]);
          endT = parseTs(right[0]);
          continue;
        }
        if (timingIdx !== -1) txtLines.push(L);
      }
      if (timingIdx === -1 || startT < 0 || endT < 0) continue;
      var txt = txtLines.join('\n').trim().replace(/<[^>]+>/g, '').trim();
      if (!txt) continue;
      cues.push({ start: startT, end: endT, text: txt });
    }
    cues.sort(function (a, c) { return a.start - c.start; });
    return cues;
  }
  function parseTs(s) {
    s = s.trim();
    var m = s.match(/^(\d+):(\d+):(\d+)[.,](\d+)$/);
    if (m) return (+m[1]) * 3600 + (+m[2]) * 60 + (+m[3]) + (+m[4]) / 1000;
    m = s.match(/^(\d+):(\d+)[.,](\d+)$/);
    if (m) return (+m[1]) * 60 + (+m[2]) + (+m[3]) / 1000;
    m = s.match(/^(\d+)(\d{3})$/);
    if (m) return (+m[1]) / 1000;
    return -1;
  }

  function findCue(t) {
    // moving index: cues are sorted; walk forward/backward from last hit.
    if (!subCues.length) return -1;
    if (cueIdx < 0 || t < subCues[cueIdx].start) cueIdx = 0;
    while (cueIdx < subCues.length && subCues[cueIdx].end <= t) cueIdx++;
    while (cueIdx > 0 && subCues[cueIdx - 1].start <= t && subCues[cueIdx - 1].end > t) cueIdx--;
    var i = subCues[cueIdx];
    if (i && t >= i.start && t < i.end) return cueIdx;
    return -1;
  }

  function renderSubs() {
    var show = subOn && activeSubKey && subCues.length;
    var idx = show ? findCue(video.currentTime) : -1;
    if (idx >= 0) {
      subOverlay.textContent = subCues[idx].text;
      subOverlay.style.display = 'block';
    } else {
      subOverlay.style.display = 'none';
    }
  }

  ccBtn.addEventListener('click', function () {
    subOn = !subOn;
    ccBtn.classList.toggle('active', subOn);
    renderSubs();
  });
  subSel.addEventListener('change', function () { selectSubtitle(subSel.value); });

  function selectSubtitle(name) {
    activeSubKey = name;
    subCues = [];
    cueIdx = -1;
    subOverlay.textContent = '';
    subOverlay.style.display = 'none';
    ccBtn.classList.toggle('active', subOn && !!name);
    if (!name) { renderSubs(); return; }
    if (name === 'dual') {
      // Original + translation stacked two lines; can take a while (translation).
      showStatus('雙字幕載入中…');
      mygo.call('PlayerService.GetDualSubtitleVTT').then(function (vtt) {
        if (!vtt) {
          // No translation into the target language for this video: fall back
          // to the single-track default instead of staying blank.
          diag('dual subtitle unavailable, fallback to single');
          subSel.value = lastSingleKey || '';
          selectSubtitle(subSel.value);
          return;
        }
        subCues = parseVTT(vtt);
        cueIdx = -1;
        diag('dual subtitle on (' + subCues.length + ' cues)');
        hideStatus();
        renderSubs();
      }).catch(function (e) {
        diag('dual subtitle failed: ' + ((e && e.message) || e));
        subSel.value = lastSingleKey || '';
        selectSubtitle(subSel.value);
      });
      return;
    }
    lastSingleKey = name;
    mygo.call('PlayerService.GetSubtitleVTT', name)
      .then(function (vtt) {
        if (!vtt) throw new Error('subtitle unavailable: ' + name);
        subCues = parseVTT(vtt);
        cueIdx = -1;
        diag('subtitle on: ' + name + ' (' + subCues.length + ' cues)');
        hideStatus();
        renderSubs();
      })
      .catch(function (e) { diag('subtitle load failed: ' + ((e && e.message) || e)); showStatus('字幕載入失敗'); });
  }

  function populateSubtitles() {
    mygo.call('PlayerService.ListSubtitles')
      .then(function (tracks) {
        if (!tracks || !tracks.length) {
          subSel.innerHTML = '<option value="">無（本影片沒有字幕）</option>';
          diag('no subtitle tracks offered');
          return;
        }
        subSel.innerHTML = '';
        var none = document.createElement('option');
        none.value = ''; none.textContent = '無';
        subSel.appendChild(none);
        var dual = document.createElement('option');
        dual.value = 'dual';
        dual.textContent = '雙字幕（原文＋翻譯）';
        subSel.appendChild(dual);
        tracks.forEach(function (t) {
          var opt = document.createElement('option');
          opt.value = t.language;
          opt.textContent = t.name || t.language;
          subSel.appendChild(opt);
        });
        // Auto-enable the ASR original (top track), like the internal player;
        // single mode. "dual" (original + translation) is a separate option.
        var autoKey = tracks[0].language;
        lastSingleKey = autoKey;
        subSel.value = autoKey;
        selectSubtitle(autoKey);
      })
      .catch(function (e) { diag('ListSubtitles failed: ' + ((e && e.message) || e)); });
  }

  // ---------- subtitle style (font/size/position/color) ----------
  function loadStyle() {
    try {
      var s = JSON.parse(localStorage.getItem('ytgo_sub_style') || 'null');
      if (s && s.font) {
        // Migrate old %-based size (2–16) to absolute px: any stored value
        // below the new px floor (16) is treated as the legacy percent.
        if (typeof s.size !== 'number' || s.size < 16) s.size = 40;
        if (typeof s.pos !== 'number') s.pos = 0;
        if (!s.color) s.color = '#ffffff';
        if (typeof s.bg !== 'number') s.bg = 55;
        return s;
      }
    } catch (e) {}
    return { font: 'Microsoft JhengHei', size: 40, pos: 0, color: '#ffffff', bg: 55 };
  }
  function saveStyle() {
    try { localStorage.setItem('ytgo_sub_style', JSON.stringify(subStyle)); } catch (e) {}
  }
  function applyStyle() {
    subOverlay.style.fontFamily = '"' + subStyle.font + '"';
    subOverlay.style.color = subStyle.color;
    subOverlay.style.bottom = subStyle.pos + '%';
    subOverlay.style.backgroundColor = 'rgba(0,0,0,' + (subStyle.bg / 100) + ')';
    styleSize();
  }
  // Absolute font size (px) — the user's 字号, independent of the video/window
  // size. Applied straight; no letterbox scaling.
  function styleSize() {
    subOverlay.style.fontSize = subStyle.size + 'px';
  }
  window.addEventListener('resize', styleSize);

  // Word/Excel-like: each font row is rendered in its own typeface so you pick
  // by how the 字形 (glyph shape) looks. A native <select> can't render
  // per-option fonts in WebView2, so this is a custom dropdown.
  var fontListBuilt = false;
  function buildFontItem(name) {
    var d = document.createElement('div');
    d.className = 'fontpick-item';
    d.dataset.font = name;
    d.style.fontFamily = '"' + name + '"';
    var s = document.createElement('span');
    s.className = 'fp-sample'; s.textContent = 'Aa 永';
    var n = document.createElement('span');
    n.className = 'fp-name'; n.textContent = name;
    d.appendChild(s); d.appendChild(n);
    d.addEventListener('click', function () { selectFont(name); });
    return d;
  }
  function markSelFont(name) {
    fontPickList.querySelectorAll('.fontpick-item').forEach(function (el) {
      el.classList.toggle('sel', el.dataset.font === name);
    });
  }
  function selectFont(name) {
    subStyle.font = name;
    saveStyle(); applyStyle();
    renderSubs(); // re-render the active cue so the new 字形 shows immediately
    fontPickCurrent.textContent = name;
    fontPickCurrent.style.fontFamily = '"' + name + '"';
    markSelFont(name);
    fontPickList.style.display = 'none';
  }
  fontPickBtn.addEventListener('click', function (e) {
    e.stopPropagation();
    if (fontPickList.style.display === 'block') { fontPickList.style.display = 'none'; return; }
    if (!fontListBuilt) return;
    markSelFont(subStyle.font);
    fontPickList.style.display = 'block';
  });
  document.addEventListener('click', function (e) {
    if (fontPickList.style.display === 'block' &&
        !fontPickList.contains(e.target) && e.target !== fontPickBtn) {
      fontPickList.style.display = 'none';
    }
  });

  mygo.call('PlayerService.GetSystemFonts')
    .then(function (fonts) {
      fontPickList.innerHTML = '';
      if (!fonts || !fonts.length) fonts = ['Microsoft JhengHei'];
      var names = fonts.slice();
      if (names.indexOf(subStyle.font) === -1) names.push(subStyle.font); // keep saved custom font
      names.forEach(function (f) { fontPickList.appendChild(buildFontItem(f)); });
      fontListBuilt = true;
      fontPickCurrent.textContent = subStyle.font;
      fontPickCurrent.style.fontFamily = '"' + subStyle.font + '"';
      markSelFont(subStyle.font);
    })
    .catch(function (e) { diag('GetSystemFonts failed: ' + ((e && e.message) || e)); });

  sizeSlider.addEventListener('input', function () {
    subStyle.size = parseInt(sizeSlider.value, 10);
    sizeVal.textContent = subStyle.size + 'px';
    saveStyle(); styleSize();
  });
  posSlider.addEventListener('input', function () {
    subStyle.pos = parseInt(posSlider.value, 10);
    posVal.textContent = subStyle.pos + '%';
    saveStyle(); applyStyle();
  });
  bgSlider.addEventListener('input', function () {
    subStyle.bg = parseInt(bgSlider.value, 10);
    bgVal.textContent = subStyle.bg + '%';
    saveStyle(); applyStyle();
  });

  var SWATCHES = ['#ffffff', '#ffff00', '#00ff00', '#ff5555', '#00ffff'];
  SWATCHES.forEach(function (c) {
    var d = document.createElement('div');
    d.className = 'swatch';
    d.style.background = c;
    d.title = c;
    d.addEventListener('click', function () { setColor(c); });
    colorRow.appendChild(d);
  });
  colorPick.addEventListener('input', function () { setColor(colorPick.value); });
  function setColor(c) {
    subStyle.color = c;
    saveStyle(); applyStyle();
    colorRow.querySelectorAll('.swatch').forEach(function (s) {
      s.classList.toggle('sel', s.style.background.toUpperCase() === c.toUpperCase());
    });
  }

  // sync the panel controls with the loaded style
  function syncStyleControls() {
    fontPickCurrent.textContent = subStyle.font;
    fontPickCurrent.style.fontFamily = '"' + subStyle.font + '"';
    markSelFont(subStyle.font);
    sizeSlider.value = String(subStyle.size); sizeVal.textContent = subStyle.size + 'px';
    posSlider.value = String(subStyle.pos); posVal.textContent = subStyle.pos + '%';
    bgSlider.value = String(subStyle.bg); bgVal.textContent = subStyle.bg + '%';
    colorPick.value = /^#([0-9a-f]{6})$/i.test(subStyle.color) ? subStyle.color : '#ffffff';
    setColor(subStyle.color);
  }
  fontBtn.addEventListener('click', function () {
    if (subPanel.classList.contains('open')) subPanel.classList.remove('open');
    else { syncStyleControls(); subPanel.classList.add('open'); }
  });
  document.getElementById('spClose').addEventListener('click', function () { subPanel.classList.remove('open'); });

  // ---------- letterbox-aware subtitle frame ----------
  function layoutFrame() {
    var stage = document.getElementById('stage');
    var sr = stage.getBoundingClientRect();
    var vw = video.videoWidth, vh = video.videoHeight;
    if (!vw || !vh) {
      frame.style.left = '0'; frame.style.top = '0';
      frame.style.width = '100%'; frame.style.height = '100%';
      styleSize();
      return;
    }
    var scale = Math.min(sr.width / vw, sr.height / vh);
    var w = vw * scale, h = vh * scale;
    frame.style.left = ((sr.width - w) / 2) + 'px';
    frame.style.top = ((sr.height - h) / 2) + 'px';
    frame.style.width = w + 'px';
    frame.style.height = h + 'px';
    styleSize();
  }
  video.addEventListener('loadedmetadata', layoutFrame);
  video.addEventListener('play', layoutFrame);
  window.addEventListener('resize', layoutFrame);
  document.addEventListener('fullscreenchange', layoutFrame);

  // ---------- fullscreen ----------
  fsBtn.addEventListener('click', function () {
    var el = document.body;
    if (document.fullscreenElement || document.webkitFullscreenElement) {
      if (document.exitFullscreen) document.exitFullscreen();
      else if (document.webkitExitFullscreen) document.webkitExitFullscreen();
    } else if (el.requestFullscreen) el.requestFullscreen();
    else if (el.webkitRequestFullscreen) el.webkitRequestFullscreen();
  });

  // ---------- auto-hide controls: fade the bar + cursor after idle ----------
  var hideTimer = null;
  function hideControls() {
    if (video.paused || video.ended) return;          // keep visible when stopped
    if (subPanel.classList.contains('open')) return;   // keep visible while styling
    if (document.activeElement && (document.activeElement.tagName === 'SELECT' || document.activeElement.tagName === 'INPUT')) return;
    bottomEl.classList.add('hidden');
    document.body.classList.add('hidecursor');
  }
  function showControls() {
    clearTimeout(hideTimer);
    bottomEl.classList.remove('hidden');
    document.body.classList.remove('hidecursor');
    if (!video.paused && !video.ended) hideTimer = setTimeout(hideControls, 3500);
  }
  document.addEventListener('mousemove', showControls, true);
  document.addEventListener('mousedown', showControls, true);
  document.addEventListener('keydown', showControls, true);
  video.addEventListener('playing', showControls);
  video.addEventListener('play', showControls);
  video.addEventListener('pause', showControls);
  fontBtn.addEventListener('click', showControls);   // opening the panel keeps controls

  // ---------- keyboard (mirror the internal mpv bindings) ----------
  document.addEventListener('keydown', function (e) {
    var tag = document.activeElement ? document.activeElement.tagName : '';
    var isRange = document.activeElement && document.activeElement.type === 'range';
    if (e.code === 'Space') { e.preventDefault(); togglePlay(); return; }
    if (isRange) return; // let the slider handle its own arrows
    if (tag === 'SELECT' || tag === 'INPUT') return;
    switch (e.code) {
      case 'ArrowLeft': e.preventDefault(); skip(-10); break;
      case 'ArrowRight': e.preventDefault(); skip(10); break;
      case 'ArrowUp': e.preventDefault(); setVolume(Math.min(1, video.volume + 0.05), false); break;
      case 'ArrowDown': e.preventDefault(); setVolume(Math.max(0, video.volume - 0.05), false); break;
      case 'Escape':
        if (document.fullscreenElement) return; // let the browser exit FS
        backToList();
        break;
    }
  });

  // ---------- back to list ----------
  function backToList() {
    try {
      localStorage.setItem('ytgo_web_player_pos', JSON.stringify({
        id: new URLSearchParams(location.search).get('id'),
        t: video.currentTime || 0,
        v: vol.value / 100,
        rate: SPEED_STEPS[speedIdx],
        delay: audioDelay,
      }));
    } catch (e) {}
    video.pause(); video.removeAttribute('src'); video.load();
    if (useAudio) { audio.pause(); audio.removeAttribute('src'); audio.load(); }
    mygo.call('PlayerService.Stop').catch(function () {});
    mygo.call('PlayerService.CloseNativePage');
  }
  document.getElementById('backBtn').addEventListener('click', backToList);

  // ---------- boot ----------
  function init() {
    var videoId = new URLSearchParams(location.search).get('id');
    if (!videoId) { showStatus('缺少影片 ID'); return; }
    showStatus('載入中…');
    diag('native init id=' + videoId);
    mygo.call('PlayerService.Play', videoId, 0, 0, 1)
      .then(function () {
        return mygo.call('PlayerService.GetCurrentStreamURLs');
      })
      .then(function (u) {
        if (!u || !u.video_url) throw new Error('no stream url');
        diag('native urls video=' + u.video_codec + '/' + u.video_mime +
          ' audio=' + (u.audio_codec || 'none') + '/' + (u.audio_mime || 'none') +
          ' dur=' + (u.duration || '?'));
        video.src = u.video_url;
        useAudio = !!u.audio_url;
        if (useAudio) audio.src = u.audio_url;
        video.preload = 'auto';
        if (useAudio) audio.preload = 'auto';

        var saved = null;
        try { saved = JSON.parse(localStorage.getItem('ytgo_web_player_pos') || 'null'); } catch (e) {}
        var v = (saved && saved.id === videoId && isFinite(saved.v)) ? saved.v : 1;
        setVolume(v, false);
        if (saved && saved.id === videoId) {
          var ri = SPEED_STEPS.indexOf(saved.rate);
          speedIdx = ri >= 0 ? ri : SPEED_STEPS.indexOf(1);
          audioDelay = isFinite(saved.delay) ? saved.delay : 0;
          delaySlider.value = String(audioDelay);
          delayValue.textContent = 'A ' + audioDelay.toFixed(1) + 's';
        }
        setBothRate();

        var resumeT = (saved && saved.id === videoId && saved.t > 0) ? saved.t : 0;
        started = true;
        video.play()
          .then(function () { diag('video play() resolved at t=' + video.currentTime); })
          .catch(function (e) { diag('video play() rejected: ' + e.message); showStatus('點「播放」開始'); });
        if (resumeT > 0) {
          video.addEventListener('loadedmetadata', function () {
            try {
              video.currentTime = Math.min(resumeT, Math.max(0, (video.duration || resumeT + 1) - 1));
              if (useAudio) audio.currentTime = audioTarget();
            } catch (e) {}
          }, { once: true });
        }
        setTimeout(function () {
          if (video.readyState < 3 && !video.error) {
            diag('video still not ready after 20s (readyState=' + video.readyState + ')');
            showStatus('影片載入中（較慢），可重試');
          }
        }, 20000);

        applyStyle();
        populateSubtitles();
      })
      .catch(function (e) {
        var msg = (e && e.message) ? e.message : String(e);
        showStatus('載入失敗: ' + msg);
        diag('native load failed: ' + msg);
      });
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();

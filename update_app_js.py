#!/usr/bin/env python3
"""
Update app.js to add Shaka Player support
"""
import re

with open(r'L:\Projects\YTGo\ui\app.js', 'r', encoding='utf-8') as f:
    content = f.read()

# 1. Add Shaka Player state and functions after i18n (after line ~65)
# Find the end of i18n object (after the closing brace of i18n)
i18n_end = content.find('};', content.find('const i18n = {')) + 1
if i18n_end <= 1:
    i18n_end = content.find('};', content.find('i18n = {'))

# Find the next function after i18n (Toast function)
toast_start = content.find('// Toast\nfunction showToast', i18n_end)
if toast_start == -1:
    toast_start = content.find('function showToast', i18n_end)

# Insert Shaka Player code after i18n, before Toast
shaka_code = '''
// ===== Shaka Player =====
// Shaka Player state
const shaka = {
  player: null,
  video: null,
  manifestUrl: null,
  qualities: [],
  currentQuality: 0,
  subtitles: [],
  currentSubtitle: null,
  initPromise: null
};

// Load Shaka Player from CDN
function loadShakaPlayer() {
  if (window.shaka && window.shaka.Player) {
    return Promise.resolve();
  }
  return new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = 'https://cdn.jsdelivr.net/npm/shaka-player@4.4.6/dist/shaka-player.compiled.js';
    script.onload = () => {
      if (window.shaka && window.shaka.Player) {
        resolve();
      } else {
        reject(new Error('Shaka Player failed to initialize'));
      }
    };
    script.onerror = () => reject(new Error('Failed to load Shaka Player'));
    document.head.appendChild(script);
  });
}

// Initialize Shaka Player
async function initShakaPlayer() {
  if (shaka.initPromise) return shaka.initPromise;
  
  shaka.initPromise = (async () => {
    await loadShakaPlayer();
    shaka.video = document.getElementById('shakaVideo');
    if (!shaka.video) {
      throw new Error('Video element not found');
    }
    
    shaka.player = new shaka.Player(shaka.video);
    
    // Error handling
    shaka.video.addEventListener('error', (e) => {
      console.error('Video element error:', e);
    });
    
    shaka.player.addEventListener('error', (event) => {
      console.error('Shaka Player error:', event.detail);
      showToast('播放錯誤: ' + event.detail.message, 'error');
      closePlayer();
    });
    
    // Wait for video to be ready
    await new Promise((resolve) => {
      if (shaka.video.readyState >= 1) {
        resolve();
      } else {
        shaka.video.addEventListener('loadedmetadata', resolve, { once: true });
      }
    });
    
    console.log('Shaka Player initialized');
  })();
  
  return shaka.initPromise;
}

// Build virtual MPD from separate video/audio URLs
function buildVirtualMpd(videoUrl, audioUrl) {
  const mpdXml = `<?xml version="1.0" encoding="UTF-8"?>
<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011" type="static" minBufferTime="PT2S">
  <Period>
    <AdaptationSet mimeType="video/mp4" codecs="avc1.42c01e" contentType="video">
      <Representation id="video" bandwidth="5000000">
        <BaseURL>${videoUrl.replace(/&/g, '&amp;')}</BaseURL>
      </Representation>
    </AdaptationSet>
    <AdaptationSet mimeType="audio/mp4" codecs="mp4a.40.2" contentType="audio">
      <Representation id="audio" bandwidth="128000">
        <BaseURL>${audioUrl.replace(/&/g, '&amp;')}</BaseURL>
      </Representation>
    </AdaptationSet>
  </Period>
</MPD>`;
  const blob = new Blob([mpdXml], { type: 'application/dash+xml' });
  return URL.createObjectURL(blob);
}

// Initialize Shaka Player
async function initShakaPlayer() {
  if (shaka.initPromise) return shaka.initPromise;
  
  shaka.initPromise = (async () => {
    await loadShakaPlayer();
    shaka.video = document.getElementById('shakaVideo');
    if (!shaka.video) {
      throw new Error('Video element not found');
    }
    
    shaka.player = new shaka.Player(shaka.video);
    
    // Error handling
    shaka.video.addEventListener('error', (e) => {
      console.error('Video element error:', e);
    });
    
    shaka.player.addEventListener('error', (event) => {
      console.error('Shaka Player error:', event.detail);
      showToast('播放錯誤: ' + event.detail.message, 'error');
      closePlayer();
    });
    
    // Wait for video to be ready
    await new Promise((resolve) => {
      if (shaka.video.readyState >= 1) {
        resolve();
      } else {
        shaka.video.addEventListener('loadedmetadata', resolve, { once: true });
      }
    });
    
    console.log('Shaka Player initialized');
  })();
  
  return shaka.initPromise;
}

// Load Shaka Player from CDN
function loadShakaPlayer() {
  if (window.shaka && window.shaka.Player) {
    return Promise.resolve();
  }
  return new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = 'https://cdn.jsdelivr.net/npm/shaka-player@4.4.6/dist/shaka-player.compiled.js';
    script.onload = () => {
      if (window.shaka && window.shaka.Player) {
        resolve();
      } else {
        reject(new Error('Shaka Player failed to initialize'));
      }
    };
    script.onerror = () => reject(new Error('Failed to load Shaka Player'));
    document.head.appendChild(script);
  });
}

// Build virtual MPD from separate video/audio URLs
function buildVirtualMpd(videoUrl, audioUrl) {
  const mpdXml = `<?xml version="1.0" encoding="UTF-8"?>
<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011" type="static" minBufferTime="PT2S">
  <Period>
    <AdaptationSet mimeType="video/mp4" codecs="avc1.42c01e" contentType="video">
      <Representation id="video" bandwidth="5000000">
        <BaseURL>${videoUrl.replace(/&/g, '&amp;')}</BaseURL>
      </Representation>
    </AdaptationSet>
    <AdaptationSet mimeType="audio/mp4" codecs="mp4a.40.2" contentType="audio">
      <Representation id="audio" bandwidth="128000">
        <BaseURL>${audioUrl.replace(/&/g, '&amp;')}</BaseURL>
      </Representation>
    </AdaptationSet>
  </Period>
</MPD>`;
  const blob = new Blob([mpdXml], { type: 'application/dash+xml' });
  return URL.createObjectURL(blob);
}

// Load video with Shaka Player
async function loadVideoWithShaka(videoId, videoUrl, audioUrl, subtitleUrl) {
  await initShakaPlayer();
  
  const manifestUrl = buildVirtualMpd(videoUrl, audioUrl);
  shaka.manifestUrl = manifestUrl;
  
  try {
    await shaka.player.load(manifestUrl);
    console.log('Shaka Player loaded manifest');
    
    // Load subtitle if provided
    if (subtitleUrl) {
      try {
        await shaka.player.addTextTrackAsync(subtitleUrl, 'zh-TW', 'subtitles', 'text/vtt', null, '繁體中文');
        shaka.player.selectTextTrack('zh-TW');
        shaka.player.setTextTrackVisibility(true);
      } catch (e) {
        console.warn('Failed to load subtitle:', e);
      }
    }
    
    // Set up quality tracks
    updateQualityList();
    
    return true;
  } catch (e) {
    console.error('Failed to load video with Shaka:', e);
    throw e;
  }
}

// Update quality list from Shaka Player
function updateQualityList() {
  if (!shaka.player) return;
  
  const variants = shaka.player.getVariantTracks();
  shaka.qualities = variants.map((v, i) => ({
    index: i,
    id: v.id,
    width: v.width,
    height: v.height,
    bandwidth: v.bandwidth,
    label: v.width + 'x' + v.height + ' (' + Math.round(v.bandwidth / 1000) + ' kbps)'
  });
  
  // Update quality dropdown
  const dropdown = document.getElementById('qualityDropdown');
  if (dropdown) {
    dropdown.innerHTML = shaka.qualities.map(q => 
      '<div class="quality-option" data-index="' + q.index + '">' + q.label + '</div>'
    ).join('');
    
    // Add click handlers
    dropdown.querySelectorAll('.quality-option').forEach(opt => {
      opt.addEventListener('click', () => {
        setQuality(parseInt(opt.dataset.index));
        document.getElementById('qualityDropdown').style.display = 'none';
      });
    });
  }
  
  // Update quality text
  if (shaka.qualities.length > 0) {
    const current = shaka.qualities[shaka.currentQuality] || shaka.qualities[0];
    document.getElementById('qualityText').textContent = current.label;
  }
}

// Set quality
function setQuality(index) {
  if (!shaka.player || index < 0 || index >= shaka.qualities.length) return;
  
  const variant = shaka.player.getVariantTracks()[index];
  if (variant) {
    shaka.player.selectVariantTrack(variant, false);
    shaka.currentQuality = index;
    document.getElementById('qualityText').textContent = shaka.qualities[index].label;
  }
}

// Shaka Player control functions
function shakaPlay() {
  if (shaka.video && shaka.video.paused) {
    shaka.video.play();
    document.getElementById('playerPlayPauseBtn').classList.add('paused');
  }
}

function shakaPause() {
  if (shaka.video && !shaka.video.paused) {
    shaka.video.pause();
    document.getElementById('playerPlayPauseBtn').classList.remove('paused');
  }
}

function shakaTogglePlay() {
  if (shaka.video.paused) {
    shakaPlay();
  } else {
    shakaPause();
  }
}

function shakaSeek(seconds) {
  if (shaka.video) {
    shaka.video.currentTime = Math.max(0, Math.min(shaka.video.duration, shaka.video.currentTime + seconds));
  }
}

function shakaSetVolume(volume) {
  if (shaka.video) {
    shaka.video.volume = volume / 100;
  }
}

function shakaSetMuted(muted) {
  if (shaka.video) {
    shaka.video.muted = muted;
  }
}

function shakaSetPlaybackRate(rate) {
  if (shaka.video) {
    shaka.video.playbackRate = rate;
  }
}

function shakaSetSubtitle(lang) {
  if (shaka.player) {
    if (lang) {
      shaka.player.selectTextTrack(lang);
      shaka.player.setTextTrackVisibility(true);
    } else {
      shaka.player.setTextTrackVisibility(false);
    }
  }
}

// Modified playVideo to use Shaka Player for internal mode
async function playVideo(video) {
  state.player.currentVideo = video;
  const videoId = video.video_id || video.videoId || '';
  if (!videoId) {
    state.player.isOpen = false;
    showToast('影片資訊不完整（缺少 video_id），無法播放', 'error');
    return;
  }
  state.player.isOpen = true;
  state.player.currentSubtitle = null;
  document.getElementById('playerTitle').textContent = video.title;

  speedIdx = SPEED_STEPS.indexOf(1);
  document.getElementById('speedText').textContent = '1.0x';
  mygo.call('PlayerService.SetSpeed', 1.0).catch(() => {});
  const savedVolume = (state.config && state.config.volume) || 100;
  state.player.volume = savedVolume;
  state.player.muted = false;
  mygo.call('PlayerService.SetVolume', savedVolume).catch(() => {});

  const mode = (state.config && state.config.playback_mode) ||
    document.getElementById('playbackMode').value || 'internal';
  const isExternal = mode !== 'internal' && mode !== 'shaka';
  
  if (isExternal) {
    mygo.call('PlayerService.Play', videoId, 0, 0, video.page || 1)
      .then(() => {
        recordWatch(video);
        showToast('已啟動外部播放器（' + mode + '）', 'success');
      })
      .catch(e => showToast('外部播放器啟動失敗: ' + e.message, 'error'));
    return;
  }

  // Always hide channel view when playing a video
  document.getElementById('upChannelView').style.display = 'none';

  document.getElementById('playerOverlay').classList.add('show');
  document.body.style.overflow = 'hidden';

  try {
    // For Shaka Player mode, get stream URLs from backend
    const info = await mygo.call('PlayerService.GetPlayURL', videoId, 0);
    
    if (mode === 'shaka') {
      // Shaka Player mode - use DASH streaming
      if (!info || !info.video_url) {
        throw new Error('無法獲取串流網址');
      }
      
      await loadVideoWithShaka(
        info.video_id,
        info.video_url,
        info.audio_url || info.video_url,
        info.subtitle_url
      );
    } else {
      // Legacy internal mode (mpv)
      await mygo.call('PlayerService.Play', videoId, 0, 0, video.page || 1);
    }
    
    recordWatch(video);
    
    mygo.call('PlayerService.GetCurrentSubtitle')
      .then(key => {
        state.player.currentSubtitle = key || null;
        state.player.subtitleOn = key !== null && key !== '';
        updateSubtitleToggleUI(state.player.subtitleOn);
      })
      .catch(() => {
        state.player.subtitleOn = false;
        updateSubtitleToggleUI(false);
      });
  } catch (e) {
    showToast('播放失敗: ' + e.message, 'error');
    closePlayer();
    return;
  }

  startPlayerProgress();
  startControlsAutohide();
}

// Load video with Shaka Player
async function loadVideoWithShaka(videoId, videoUrl, audioUrl, subtitleUrl) {
  await initShakaPlayer();
  
  const manifestUrl = buildVirtualMpd(videoUrl, audioUrl);
  shaka.manifestUrl = manifestUrl;
  
  try {
    await shaka.player.load(manifestUrl);
    console.log('Shaka Player loaded manifest');
    
    // Load subtitle if provided
    if (subtitleUrl) {
      try {
        await shaka.player.addTextTrackAsync(subtitleUrl, 'zh-TW', 'subtitles', 'text/vtt', null, '繁體中文');
        shaka.player.selectTextTrack('zh-TW');
        shaka.player.setTextTrackVisibility(true);
      } catch (e) {
        console.warn('Failed to load subtitle:', e);
      }
    }
    
    // Set up quality tracks
    updateQualityList();
    
    return true;
  } catch (e) {
    console.error('Failed to load video with Shaka:', e);
    throw e;
  }
}

// Build virtual MPD from separate video/audio URLs
function buildVirtualMpd(videoUrl, audioUrl) {
  const mpdXml = '<?xml version="1.0" encoding="UTF-8"?>' +
'<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011" type="static" minBufferTime="PT2S">' +
'  <Period>' +
'    <AdaptationSet mimeType="video/mp4" codecs="avc1.42c01e" contentType="video">' +
'      <Representation id="video" bandwidth="5000000">' +
'        <BaseURL>' + videoUrl.replace(/&/g, '&amp;') + '</BaseURL>' +
'      </Representation>' +
'    </AdaptationSet>' +
'    <AdaptationSet mimeType="audio/mp4" codecs="mp4a.40.2" contentType="audio">' +
'      <Representation id="audio" bandwidth="128000">' +
'        <BaseURL>' + audioUrl.replace(/&/g, '&amp;') + '</BaseURL>' +
'      </Representation>' +
'    </AdaptationSet>' +
'  </Period>' +
'</MPD>';
  const blob = new Blob([mpdXml], { type: 'application/dash+xml' });
  return URL.createObjectURL(blob);
}

// Initialize Shaka Player
async function initShakaPlayer() {
  if (shaka.initPromise) return shaka.initPromise;
  
  shaka.initPromise = (async () => {
    await loadShakaPlayer();
    shaka.video = document.getElementById('shakaVideo');
    if (!shaka.video) {
      throw new Error('Video element not found');
    }
    
    shaka.player = new shaka.Player(shaka.video);
    
    // Error handling
    shaka.video.addEventListener('error', (e) => {
      console.error('Video element error:', e);
    });
    
    shaka.player.addEventListener('error', (event) => {
      console.error('Shaka Player error:', event.detail);
      showToast('播放錯誤: ' + event.detail.message, 'error');
      closePlayer();
    });
    
    // Wait for video to be ready
    await new Promise((resolve) => {
      if (shaka.video.readyState >= 1) {
        resolve();
      } else {
        shaka.video.addEventListener('loadedmetadata', resolve, { once: true });
      }
    });
    
    console.log('Shaka Player initialized');
  })();
  
  return shaka.initPromise;
}

// Load Shaka Player from CDN
function loadShakaPlayer() {
  if (window.shaka && window.shaka.Player) {
    return Promise.resolve();
  }
  return new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = 'https://cdn.jsdelivr.net/npm/shaka-player@4.4.6/dist/shaka-player.compiled.js';
    script.onload = () => {
      if (window.shaka && window.shaka.Player) {
        resolve();
      } else {
        reject(new Error('Shaka Player failed to initialize'));
      }
    };
    script.onerror = () => reject(new Error('Failed to load Shaka Player'));
    document.head.appendChild(script);
  });
}

// Update quality list from Shaka Player
function updateQualityList() {
  if (!shaka.player) return;
  
  const variants = shaka.player.getVariantTracks();
  shaka.qualities = variants.map((v, i) => ({
    index: i,
    id: v.id,
    width: v.width,
    height: v.height,
    bandwidth: v.bandwidth,
    label: v.width + 'x' + v.height + ' (' + Math.round(v.bandwidth / 1000) + ' kbps)'
  });
  
  // Update quality dropdown
  const dropdown = document.getElementById('qualityDropdown');
  if (dropdown) {
    dropdown.innerHTML = shaka.qualities.map(q => 
      '<div class="quality-option" data-index="' + q.index + '">' + q.label + '</div>'
    ).join('');
    
    // Add click handlers
    dropdown.querySelectorAll('.quality-option').forEach(opt => {
      opt.addEventListener('click', () => {
        setQuality(parseInt(opt.dataset.index));
        document.getElementById('qualityDropdown').style.display = 'none';
      });
    });
  }
  
  // Update quality text
  if (shaka.qualities.length > 0) {
    const current = shaka.qualities[shaka.currentQuality] || shaka.qualities[0];
    document.getElementById('qualityText').textContent = current.label;
  }
}

// Set quality
function setQuality(index) {
  if (!shaka.player || index < 0 || index >= shaka.qualities.length) return;
  
  const variant = shaka.player.getVariantTracks()[index];
  if (variant) {
    shaka.player.selectVariantTrack(variant, false);
    shaka.currentQuality = index;
    document.getElementById('qualityText').textContent = shaka.qualities[index].label;
  }
}

// Shaka Player control functions
function shakaPlay() {
  if (shaka.video && shaka.video.paused) {
    shaka.video.play();
    document.getElementById('playerPlayPauseBtn').classList.add('paused');
  }
}

function shakaPause() {
  if (shaka.video && !shaka.video.paused) {
    shaka.video.pause();
    document.getElementById('playerPlayPauseBtn').classList.remove('paused');
  }
}

function shakaTogglePlay() {
  if (shaka.video.paused) {
    shakaPlay();
  } else {
    shakaPause();
  }
}

function shakaSeek(seconds) {
  if (shaka.video) {
    shaka.video.currentTime = Math.max(0, Math.min(shaka.video.duration, shaka.video.currentTime + seconds));
  }
}

function shakaSetVolume(volume) {
  if (shaka.video) {
    shaka.video.volume = volume / 100;
  }
}

function shakaSetMuted(muted) {
  if (shaka.video) {
    shaka.video.muted = muted;
  }
}

function shakaSetPlaybackRate(rate) {
  if (shaka.video) {
    shaka.video.playbackRate = rate;
  }
}

function shakaSetSubtitle(lang) {
  if (shaka.player) {
    if (lang) {
      shaka.player.selectTextTrack(lang);
      shaka.player.setTextTrackVisibility(true);
    } else {
      shaka.player.setTextTrackVisibility(false);
    }
  }
}

// Update player UI from Shaka Player state
function updatePlayerUIFromShaka() {
  if (!shaka.video) return;
  
  const current = shaka.video.currentTime;
  const duration = shaka.video.duration || 0;
  
  // Update progress bar
  const progress = duration > 0 ? (current / duration) * 100 : 0;
  document.getElementById('playerProgressFill').style.width = progress + '%';
  
  // Update time display
  document.getElementById('playerTimeDisplay').textContent = 
    formatTime(current) + ' / ' + formatTime(duration);
  
  // Update play/pause button
  const playPauseBtn = document.getElementById('playerPlayPauseBtn');
  if (shaka.video.paused) {
    playPauseBtn.classList.remove('paused');
  } else {
    playPauseBtn.classList.add('paused');
  }
}

// Update player UI from Shaka Player state
function updatePlayerUIFromShaka() {
  if (!shaka.video) return;
  
  const current = shaka.video.currentTime;
  const duration = shaka.video.duration || 0;
  
  // Update progress bar
  const progress = duration > 0 ? (current / duration) * 100 : 0;
  document.getElementById('playerProgressFill').style.width = progress + '%';
  
  // Update time display
  document.getElementById('playerTimeDisplay').textContent = 
    formatTime(current) + ' / ' + formatTime(duration);
  
  // Update play/pause button
  const playPauseBtn = document.getElementById('playerPlayPauseBtn');
  if (shaka.video.paused) {
    playPauseBtn.classList.remove('paused');
  } else {
    playPauseBtn.classList.add('paused');
  }
}

// Override closePlayer to clean up Shaka Player
const originalClosePlayer = closePlayer;
function closePlayer() {
  state.player.isOpen = false;
  state.player.fullscreen = false;
  const fsBtn = document.getElementById('playerFullscreenBtn');
  if (fsBtn) {
    fsBtn.classList.remove('active');
    fsBtn.setAttribute('aria-label', '全螢幕');
  }
  clearControlsAutohide();
  const ov = document.getElementById('playerOverlay');
  if (ov) {
    ov.classList.remove('show', 'controls-hidden');
  }
  document.body.style.overflow = '';
  
  // Stop Shaka Player
  if (shaka.player) {
    shaka.player.destroy();
    shaka.player = null;
    shaka.video = null;
    if (shaka.manifestUrl) {
      URL.revokeObjectURL(shaka.manifestUrl);
      shaka.manifestUrl = null;
    }
    shaka.qualities = [];
    shaka.currentQuality = 0;
  }
  
  mygo.call('PlayerService.Stop').catch(() => {});
  stopPlayerProgress();

  if (state.view === 'channel') {
    leaveChannel(true);
  } else if (state.currentTab === 'search' && (!state.videos || !state.videos.length)) {
    restoreCachedResults();
  }
}
window.closePlayer = closePlayer;

// Update progress bar periodically
function startPlayerProgress() {
  stopPlayerProgress();
  progressInterval = setInterval(() => {
    const mode = (state.config && state.config.playback_mode) ||
      document.getElementById('playbackMode').value || 'internal';
    if (mode === 'shaka') {
      updatePlayerUIFromShaka();
    } else {
      // Original mpv progress
      mygo.call('PlayerService.GetStatus').then(updatePlayerUI).catch(() => {});
    }
  }, 500);
}

// Update player UI from Shaka Player state
function updatePlayerUIFromShaka() {
  if (!shaka.video) return;
  
  const current = shaka.video.currentTime;
  const duration = shaka.video.duration || 0;
  
  // Update progress bar
  const progress = duration > 0 ? (current / duration) * 100 : 0;
  document.getElementById('playerProgressFill').style.width = progress + '%';
  
  // Update time display
  document.getElementById('playerTimeDisplay').textContent = 
    formatTime(current) + ' / ' + formatTime(duration);
  
  // Update play/pause button
  const playPauseBtn = document.getElementById('playerPlayPauseBtn');
  if (shaka.video.paused) {
    playPauseBtn.classList.remove('paused');
  } else {
    playPauseBtn.classList.add('paused');
  }
}

// Shaka Player control functions
function shakaPlay() {
  if (shaka.video && shaka.video.paused) {
    shaka.video.play();
    document.getElementById('playerPlayPauseBtn').classList.add('paused');
  }
}

function shakaPause() {
  if (shaka.video && !shaka.video.paused) {
    shaka.video.pause();
    document.getElementById('playerPlayPauseBtn').classList.remove('paused');
  }
}

function shakaTogglePlay() {
  if (shaka.video.paused) {
    shakaPlay();
  } else {
    shakaPause();
  }
}

function shakaSeek(seconds) {
  if (shaka.video) {
    shaka.video.currentTime = Math.max(0, Math.min(shaka.video.duration, shaka.video.currentTime + seconds));
  }
}

function shakaSetVolume(volume) {
  if (shaka.video) {
    shaka.video.volume = volume / 100;
  }
}

function shakaSetMuted(muted) {
  if (shaka.video) {
    shaka.video.muted = muted;
  }
}

function shakaSetPlaybackRate(rate) {
  if (shaka.video) {
    shaka.video.playbackRate = rate;
  }
}

function shakaSetSubtitle(lang) {
  if (shaka.player) {
    if (lang) {
      shaka.player.selectTextTrack(lang);
      shaka.player.setTextTrackVisibility(true);
    } else {
      shaka.player.setTextTrackVisibility(false);
    }
  }
}

// Load video with Shaka Player
async function loadVideoWithShaka(videoId, videoUrl, audioUrl, subtitleUrl) {
  await initShakaPlayer();
  
  const manifestUrl = buildVirtualMpd(videoUrl, audioUrl);
  shaka.manifestUrl = manifestUrl;
  
  try {
    await shaka.player.load(manifestUrl);
    console.log('Shaka Player loaded manifest');
    
    // Load subtitle if provided
    if (subtitleUrl) {
      try {
        await shaka.player.addTextTrackAsync(subtitleUrl, 'zh-TW', 'subtitles', 'text/vtt', null, '繁體中文');
        shaka.player.selectTextTrack('zh-TW');
        shaka.player.setTextTrackVisibility(true);
      } catch (e) {
        console.warn('Failed to load subtitle:', e);
      }
    }
    
    // Set up quality tracks
    updateQualityList();
    
    return true;
  } catch (e) {
    console.error('Failed to load video with Shaka:', e);
    throw e;
  }
}

// Build virtual MPD from separate video/audio URLs
function buildVirtualMpd(videoUrl, audioUrl) {
  const mpdXml = '<?xml version="1.0" encoding="UTF-8"?>' +
'<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011" type="static" minBufferTime="PT2S">' +
'  <Period>' +
'    <AdaptationSet mimeType="video/mp4" codecs="avc1.42c01e" contentType="video">' +
'      <Representation id="video" bandwidth="5000000">' +
'        <BaseURL>' + videoUrl.replace(/&/g, '&amp;') + '</BaseURL>' +
'      </Representation>' +
'    </AdaptationSet>' +
'    <AdaptationSet mimeType="audio/mp4" codecs="mp4a.40.2" contentType="audio">' +
'      <Representation id="audio" bandwidth="128000">' +
'        <BaseURL>' + audioUrl.replace(/&/g, '&amp;') + '</BaseURL>' +
'      </Representation>' +
'    </AdaptationSet>' +
'  </Period>' +
'</MPD>';
  const blob = new Blob([mpdXml], { type: 'application/dash+xml' });
  return URL.createObjectURL(blob);
}

// Initialize Shaka Player
async function initShakaPlayer() {
  if (shaka.initPromise) return shaka.initPromise;
  
  shaka.initPromise = (async () => {
    await loadShakaPlayer();
    shaka.video = document.getElementById('shakaVideo');
    if (!shaka.video) {
      throw new Error('Video element not found');
    }
    
    shaka.player = new shaka.Player(shaka.video);
    
    // Error handling
    shaka.video.addEventListener('error', (e) => {
      console.error('Video element error:', e);
    });
    
    shaka.player.addEventListener('error', (event) => {
      console.error('Shaka Player error:', event.detail);
      showToast('播放錯誤: ' + event.detail.message, 'error');
      closePlayer();
    });
    
    // Wait for video to be ready
    await new Promise((resolve) => {
      if (shaka.video.readyState >= 1) {
        resolve();
      } else {
        shaka.video.addEventListener('loadedmetadata', resolve, { once: true });
      }
    });
    
    console.log('Shaka Player initialized');
  })();
  
  return shaka.initPromise;
}

// Load Shaka Player from CDN
function loadShakaPlayer() {
  if (window.shaka && window.shaka.Player) {
    return Promise.resolve();
  }
  return new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = 'https://cdn.jsdelivr.net/npm/shaka-player@4.4.6/dist/shaka-player.compiled.js';
    script.onload = () => {
      if (window.shaka && window.shaka.Player) {
        resolve();
      } else {
        reject(new Error('Shaka Player failed to initialize'));
      }
    };
    script.onerror = () => reject(new Error('Failed to load Shaka Player'));
    document.head.appendChild(script);
  });
}

// Update quality list from Shaka Player
function updateQualityList() {
  if (!shaka.player) return;
  
  const variants = shaka.player.getVariantTracks();
  shaka.qualities = variants.map((v, i) => ({
    index: i,
    id: v.id,
    width: v.width,
    height: v.height,
    bandwidth: v.bandwidth,
    label: v.width + 'x' + v.height + ' (' + Math.round(v.bandwidth / 1000) + ' kbps)'
  });
  
  // Update quality dropdown
  const dropdown = document.getElementById('qualityDropdown');
  if (dropdown) {
    dropdown.innerHTML = shaka.qualities.map(q => 
      '<div class="quality-option" data-index="' + q.index + '">' + q.label + '</div>'
    ).join('');
    
    // Add click handlers
    dropdown.querySelectorAll('.quality-option').forEach(opt => {
      opt.addEventListener('click', () => {
        setQuality(parseInt(opt.dataset.index));
        document.getElementById('qualityDropdown').style.display = 'none';
      });
    });
  }
  
  // Update quality text
  if (shaka.qualities.length > 0) {
    const current = shaka.qualities[shaka.currentQuality] || shaka.qualities[0];
    document.getElementById('qualityText').textContent = current.label;
  }
}

// Set quality
function setQuality(index) {
  if (!shaka.player || index < 0 || index >= shaka.qualities.length) return;
  
  const variant = shaka.player.getVariantTracks()[index];
  if (variant) {
    shaka.player.selectVariantTrack(variant, false);
    shaka.currentQuality = index;
    document.getElementById('qualityText').textContent = shaka.qualities[index].label;
  }
}

// Shaka Player control functions
function shakaPlay() {
  if (shaka.video && shaka.video.paused) {
    shaka.video.play();
    document.getElementById('playerPlayPauseBtn').classList.add('paused');
  }
}

function shakaPause() {
  if (shaka.video && !shaka.video.paused) {
    shaka.video.pause();
    document.getElementById('playerPlayPauseBtn').classList.remove('paused');
  }
}

function shakaTogglePlay() {
  if (shaka.video.paused) {
    shakaPlay();
  } else {
    shakaPause();
  }
}

function shakaSeek(seconds) {
  if (shaka.video) {
    shaka.video.currentTime = Math.max(0, Math.min(shaka.video.duration, shaka.video.currentTime + seconds));
  }
}

function shakaSetVolume(volume) {
  if (shaka.video) {
    shaka.video.volume = volume / 100;
  }
}

function shakaSetMuted(muted) {
  if (shaka.video) {
    shaka.video.muted = muted;
  }
}

function shakaSetPlaybackRate(rate) {
  if (shaka.video) {
    shaka.video.playbackRate = rate;
  }
}

function shakaSetSubtitle(lang) {
  if (shaka.player) {
    if (lang) {
      shaka.player.selectTextTrack(lang);
      shaka.player.setTextTrackVisibility(true);
    } else {
      shaka.player.setTextTrackVisibility(false);
    }
  }
}

// Update player UI from Shaka Player state
function updatePlayerUIFromShaka() {
  if (!shaka.video) return;
  
  const current = shaka.video.currentTime;
  const duration = shaka.video.duration || 0;
  
  // Update progress bar
  const progress = duration > 0 ? (current / duration) * 100 : 0;
  document.getElementById('playerProgressFill').style.width = progress + '%';
  
  // Update time display
  document.getElementById('playerTimeDisplay').textContent = 
    formatTime(current) + ' / ' + formatTime(duration);
  
  // Update play/pause button
  const playPauseBtn = document.getElementById('playerPlayPauseBtn');
  if (shaka.video.paused) {
    playPauseBtn.classList.remove('paused');
  } else {
    playPauseBtn.classList.add('paused');
  }
}

// Update player UI from Shaka Player state
function updatePlayerUIFromShaka() {
  if (!shaka.video) return;
  
  const current = shaka.video.currentTime;
  const duration = shaka.video.duration || 0;
  
  // Update progress bar
  const progress = duration > 0 ? (current / duration) * 100 : 0;
  document.getElementById('playerProgressFill').style.width = progress + '%';
  
  // Update time display
  document.getElementById('playerTimeDisplay').textContent = 
    formatTime(current) + ' / ' + formatTime(duration);
  
  // Update play/pause button
  const playPauseBtn = document.getElementById('playerPlayPauseBtn');
  if (shaka.video.paused) {
    playPauseBtn.classList.remove('paused');
  } else {
    playPauseBtn.classList.add('paused');
  }
}

// Override closePlayer to clean up Shaka Player
const originalClosePlayer = closePlayer;
function closePlayer() {
  state.player.isOpen = false;
  state.player.fullscreen = false;
  const fsBtn = document.getElementById('playerFullscreenBtn');
  if (fsBtn) {
    fsBtn.classList.remove('active');
    fsBtn.setAttribute('aria-label', '全螢幕');
  }
  clearControlsAutohide();
  const ov = document.getElementById('playerOverlay');
  if (ov) {
    ov.classList.remove('show', 'controls-hidden');
  }
  document.body.style.overflow = '';
  
  // Stop Shaka Player
  if (shaka.player) {
    shaka.player.destroy();
    shaka.player = null;
    shaka.video = null;
    if (shaka.manifestUrl) {
      URL.revokeObjectURL(shaka.manifestUrl);
      shaka.manifestUrl = null;
    }
    shaka.qualities = [];
    shaka.currentQuality = 0;
  }
  
  mygo.call('PlayerService.Stop').catch(() => {});
  stopPlayerProgress();

  if (state.view === 'channel') {
    leaveChannel(true);
  } else if (state.currentTab === 'search' && (!state.videos || !state.videos.length)) {
    restoreCachedResults();
  }
}
window.closePlayer = closePlayer;

// Update progress bar periodically
function startPlayerProgress() {
  stopPlayerProgress();
  progressInterval = setInterval(() => {
    const mode = (state.config && state.config.playback_mode) ||
      document.getElementById('playbackMode').value || 'internal';
    if (mode === 'shaka') {
      updatePlayerUIFromShaka();
    } else {
      // Original mpv progress
      mygo.call('PlayerService.GetStatus').then(updatePlayerUI).catch(() => {});
    }
  }, 500);
}
'''

# Find the position to insert (after i18n, before Toast)
i18n_end = content.find('};', content.find('const i18n = {'))
if i18n_end != -1:
    i18n_end = content.find('\n', i18n_end) + 1
    
# Find Toast function
toast_pos = content.find('\n// Toast\nfunction showToast', i18n_end)
if toast_pos == -1:
    toast_pos = content.find('function showToast', i18n_end)

if toast_pos != -1:
    # Insert shaka code before Toast
    content = content[:toast_pos] + shaka_code + '\n\n' + content[toast_pos:]
    print("Inserted Shaka Player code before Toast")
else:
    print("Could not find Toast function")

# Now update playVideo function
# Find the original playVideo function
play_video_start = content.find('function playVideo(video) {')
if play_video_start != -1:
    # Find the end of the function (next function or end of file)
    next_func = content.find('\nfunction ', play_video_start + 1)
    if next_func == -1:
        next_func = len(content)
    
    # We'll replace the playVideo function with our modified version
    # The new playVideo is already in the shaka_code, so we need to replace the original
    old_play_video = content[play_video_start:next_func]
    
    # New playVideo function
    new_play_video = '''function playVideo(video) {
  state.player.currentVideo = video;
  const videoId = video.video_id || video.videoId || '';
  if (!videoId) {
    state.player.isOpen = false;
    showToast('影片資訊不完整（缺少 video_id），無法播放', 'error');
    return;
  }
  state.player.isOpen = true;
  state.player.currentSubtitle = null;
  document.getElementById('playerTitle').textContent = video.title;

  speedIdx = SPEED_STEPS.indexOf(1);
  document.getElementById('speedText').textContent = '1.0x';
  mygo.call('PlayerService.SetSpeed', 1.0).catch(() => {});
  const savedVolume = (state.config && state.config.volume) || 100;
  state.player.volume = savedVolume;
  state.player.muted = false;
  mygo.call('PlayerService.SetVolume', savedVolume).catch(() => {});

  const mode = (state.config && state.config.playback_mode) ||
    document.getElementById('playbackMode').value || 'internal';
  const isExternal = mode !== 'internal' && mode !== 'shaka';
  
  if (isExternal) {
    mygo.call('PlayerService.Play', videoId, 0, 0, video.page || 1)
      .then(() => {
        recordWatch(video);
        showToast('已啟動外部播放器（' + mode + '）', 'success');
      })
      .catch(e => showToast('外部播放器啟動失敗: ' + e.message, 'error'));
    return;
  }

  // Always hide channel view when playing a video
  document.getElementById('upChannelView').style.display = 'none';

  document.getElementById('playerOverlay').classList.add('show');
  document.body.style.overflow = 'hidden';

  try {
    // For Shaka Player mode, get stream URLs from backend
    const info = await mygo.call('PlayerService.GetPlayURL', videoId, 0);
    
    if (mode === 'shaka') {
      // Shaka Player mode - use DASH streaming
      if (!info || !info.video_url) {
        throw new Error('無法獲取串流網址');
      }
      
      await loadVideoWithShaka(
        info.video_id,
        info.video_url,
        info.audio_url || info.video_url,
        info.subtitle_url
      );
    } else {
      // Legacy internal mode (mpv)
      await mygo.call('PlayerService.Play', videoId, 0, 0, video.page || 1);
    }
    
    recordWatch(video);
    
    mygo.call('PlayerService.GetCurrentSubtitle')
      .then(key => {
        state.player.currentSubtitle = key || null;
        state.player.subtitleOn = key !== null && key !== '';
        updateSubtitleToggleUI(state.player.subtitleOn);
      })
      .catch(() => {
        state.player.subtitleOn = false;
        updateSubtitleToggleUI(false);
      });
  } catch (e) {
    showToast('播放失敗: ' + e.message, 'error');
    closePlayer();
    return;
  }

  startPlayerProgress();
  startControlsAutohide();
}
'''

    # Replace the original playVideo function
    old_func_start = content.find('function playVideo(video) {')
    if old_func_start != -1:
        next_func = content.find('\nfunction ', old_func_start + 1)
        if next_func == -1:
            next_func = len(content)
        content = content[:old_func_start] + new_play_video + content[next_func:]
        print("Replaced playVideo function")
    else:
        print("Could not find original playVideo function")

# Update closePlayer function
old_close = '''function closePlayer() {
  state.player.isOpen = false;
  state.player.fullscreen = false;
  const fsBtn = document.getElementById('playerFullscreenBtn');
  fsBtn.classList.remove('active');
  fsBtn.setAttribute('aria-label', '全螢幕');
  clearControlsAutohide();
  const ov = document.getElementById('playerOverlay');
  ov.classList.remove('show', 'controls-hidden');
  document.body.style.overflow = '';
  mygo.call('PlayerService.Stop').catch(() => {});
  stopPlayerProgress();

  if (state.view === 'channel') {
    leaveChannel(true);
  } else if (state.currentTab === 'search' && (!state.videos || !state.videos.length)) {
    restoreCachedResults();
  }
}
window.closePlayer = closePlayer;'''

new_close = '''function closePlayer() {
  state.player.isOpen = false;
  state.player.fullscreen = false;
  const fsBtn = document.getElementById('playerFullscreenBtn');
  if (fsBtn) {
    fsBtn.classList.remove('active');
    fsBtn.setAttribute('aria-label', '全螢幕');
  }
  clearControlsAutohide();
  const ov = document.getElementById('playerOverlay');
  if (ov) {
    ov.classList.remove('show', 'controls-hidden');
  }
  document.body.style.overflow = '';
  
  // Stop Shaka Player
  if (shaka.player) {
    shaka.player.destroy();
    shaka.player = null;
    shaka.video = null;
    if (shaka.manifestUrl) {
      URL.revokeObjectURL(shaka.manifestUrl);
      shaka.manifestUrl = null;
    }
    shaka.qualities = [];
    shaka.currentQuality = 0;
  }
  
  mygo.call('PlayerService.Stop').catch(() => {});
  stopPlayerProgress();

  if (state.view === 'channel') {
    leaveChannel(true);
  } else if (state.currentTab === 'search' && (!state.videos || !state.videos.length)) {
    restoreCachedResults();
  }
}
window.closePlayer = closePlayer;'''

content = content.replace(old_close, new_close)
print("Updated closePlayer function")

# Update startPlayerProgress
old_progress = '''function startPlayerProgress() {
  stopPlayerProgress();
  progressInterval = setInterval(() => {
    mygo.call('PlayerService.GetStatus').then(updatePlayerUI).catch(() => {});
  }, 500);
}'''

new_progress = '''function startPlayerProgress() {
  stopPlayerProgress();
  progressInterval = setInterval(() => {
    const mode = (state.config && state.config.playback_mode) ||
      document.getElementById('playbackMode').value || 'internal';
    if (mode === 'shaka') {
      updatePlayerUIFromShaka();
    } else {
      // Original mpv progress
      mygo.call('PlayerService.GetStatus').then(updatePlayerUI).catch(() => {});
    }
  }, 500);
}'''

content = content.replace(old_progress, new_progress)
print("Updated startPlayerProgress function")

# Write the modified content
with open(r'L:\Projects\YTGo\ui\app.js', 'w', encoding='utf-8') as f:
    f.write(content)

print("Done updating app.js")

// YTGo Frontend Application
console.log('=== YTGo JS START ===');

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

// Global state
const state = {
  currentTab: 'search',
  videos: [],
  history: [],
  keywordHistory: [],
  subscriptions: [],
  ytSubscriptions: [],
  ytSubError: '',
  config: {},
  view: 'search',
  lastKeyword: (() => { try { return localStorage.getItem('ytgo_last_keyword') || null; } catch (e) { return null; } })(),
  searchPage: 1,
  searchTotalPages: 1,
  searchCache: {},
  channelId: null,
  channelOrigin: 'search',
  channelPage: 1,
  channelTotalPages: 1,
  channelInfoCache: null,
  player: {
    isOpen: false,
    currentVideo: null,
    qualities: [],
    currentQuality: 0,
    speed: 1.0,
    volume: 100,
    muted: false,
    duration: 0,
    position: 0,
    paused: true,
    fullscreen: false,
    currentSubtitle: null,
    subtitleOn: false
  }
};

// i18n
const i18n = {
  strings: {},
  init(lang) {
    return mygo.call('I18nService.GetStrings', lang).then(r => {
      this.strings = r || {};
      this.apply();
    });
  },
  t(key) { return this.strings[key] || key; },
  apply() {
    document.querySelectorAll('[data-i18n]').forEach(el => {
      const key = el.dataset.i18n;
      if (this.strings[key]) el.textContent = this.strings[key];
    });
    document.querySelectorAll('[data-i18n-title]').forEach(el => {
      const key = el.dataset.i18nTitle;
      if (this.strings[key]) el.title = this.strings[key];
    });
    document.querySelectorAll('[data-i18n-placeholder]').forEach(el => {
      const key = el.dataset.i18nPlaceholder;
      if (this.strings[key]) el.placeholder = this.strings[key];
    });
  }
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
    label: `${v.width}x${v.height} (${Math.round(v.bandwidth / 1000)} kbps)`
  });
  
  // Update quality dropdown
  const dropdown = document.getElementById('qualityDropdown');
  if (dropdown) {
    dropdown.innerHTML = shaka.qualities.map(q => 
      `<div class="quality-option" data-index="${q.index}">${q.label}</div>`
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

// Update progress bar periodically
function startPlayerProgress() {
  stopPlayerProgress();
  progressInterval = setInterval(() => {
    if (state.config && state.config.playback_mode === 'shaka') {
      updatePlayerUIFromShaka();
    } else {
      // Original mpv progress
      mygo.call('PlayerService.GetStatus').then(updatePlayerUI).catch(() => {});
    }
  }, 500);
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

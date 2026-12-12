// YTGo Frontend Application
console.log('=== YTGo JS START ===');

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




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
  searchSort: 'default',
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
  t(key, vars) {
    let s = this.strings[key] || key;
    if (vars) {
      for (const k of Object.keys(vars)) {
        s = s.replace(new RegExp('\\{' + k + '\\}', 'g'), vars[k]);
      }
    }
    return s;
  },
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

// Toast
function showToast(message, type = 'info', duration = 4000) {
  const container = document.getElementById('toastContainer');
  const toast = document.createElement('div');
  toast.className = `toast ${type}`;
  const icons = {
    success: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>',
    error: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/></svg>',
    warning: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>',
    info: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>'
  };
  toast.innerHTML = icons[type] + '<span class="toast-text">' + message + '</span>';
  container.appendChild(toast);
  setTimeout(() => toast.remove(), duration);
}

// Theme
function applyTheme(theme) {
  const root = document.documentElement;
  if (theme === 'auto') {
    const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
    theme = prefersDark ? 'dark' : 'light';
  }
  root.dataset.theme = theme;
  document.getElementById('themeSelect').value = theme;
  updateThemeIcon(theme);
  mygo.call('ThemeService.GetThemeCSS', theme).then(css => {
    document.getElementById('theme-style').textContent = css;
  });
}

function updateThemeIcon(theme) {
  const btn = document.getElementById('themeBtn');
  const isDark = theme === 'dark';
  btn.querySelector('.icon-sun').style.display = isDark ? 'block' : 'none';
  btn.querySelector('.icon-moon').style.display = isDark ? 'none' : 'block';
}

function toggleTheme() {
  const current = document.documentElement.dataset.theme || 'dark';
  const next = current === 'dark' ? 'light' : 'dark';
  applyTheme(next);
  saveConfig({ theme: next });
}

// Modal helpers
function showModal(id) { document.getElementById(id).classList.add('show'); }
function hideModal(id) { document.getElementById(id).classList.remove('show'); }

// Null-safe event binding: only binds when the element exists, so one missing
// element can never abort the rest of the DOMContentLoaded binding block.
function bindEvent(id, event, handler) {
  const el = document.getElementById(id);
  if (el) el.addEventListener(event, handler);
}

function setSearchKeywordLabel(keyword) {
  const el = document.getElementById('searchKeywordLabel');
  if (!el) return;
  if (!keyword) { el.style.display = 'none'; el.textContent = ''; return; }
  el.textContent = '搜尋：' + keyword;
  el.style.display = 'inline-flex';
}

// Search
let searchAbort = null;
async function doSearch(keyword, page = 1, pageToken = '') {
  console.log('=== doSearch entry ===', JSON.stringify(keyword), 'page', page);
  if (!keyword || !keyword.trim()) {
    console.warn('=== doSearch aborted: empty keyword ===');
    return;
  }
  const btn = document.getElementById('searchBtn');
  btn.classList.add('loading');
  btn.disabled = true;
  if (state.view === 'channel') leaveChannel();
  try {
    const call = mygo.call('SearchService.Search', keyword, page, pageToken);
    const timeout = new Promise((_, rej) =>
      setTimeout(() => rej(new Error('搜尋逾時（25 秒）')), 25000));
    const res = await Promise.race([call, timeout]);
    console.log('=== Search resolved ===', res && Object.keys(res), 'results:', res && res.results ? res.results.length : 'N/A');
    let results = res && res.results;
    if (!results && Array.isArray(res)) results = res;
    results = results || [];

    if (!state.searchCache[keyword]) {
      state.searchCache[keyword] = { pages: {}, tokens: {}, total: 0, loading: false };
    }
    const cache = state.searchCache[keyword];
    cache.pages[page] = results;
    if (res.next_token) cache.tokens[page + 1] = res.next_token;
    cache.total = res.total || 0;

    state.videos = results;
    state.searchSort = 'default';
    state.lastKeyword = keyword;
    const inputEl = document.getElementById('searchInput');
    // Don't leave the searched keyword sitting in the box; the "搜尋：xxx"
    // label keeps the context. (Only clear on the initial page-1 search.)
    if (page === 1 && inputEl) {
      inputEl.value = '';
      updateSearchClear();
    }
    setSearchKeywordLabel(keyword);
    try {
      localStorage.setItem('ytgo_last_keyword', keyword);
    } catch (e) {}
    state.searchPage = res.page || 1;
    state.searchTotalPages = res.total_pages || 1;
    updateSortBtnState();
    // Persist the in-memory page cache (all fetched pages + tokens + current
    // page) so a reopened app can navigate pages 2-6 without re-searching.
    saveSearchCache();
    state.view = 'search';
    try {
      renderVideoGrid('searchGrid', results);
      renderSearchPager(state.searchPage, 6, cache.total);
      updatePageIndicator(state.searchPage, 6, cache.total);
      saveSession();
      updateSearchClear();
      if (results.length > 0) {
        showToast(`已載入 ${results.length} 筆結果（第 ${state.searchPage} / 6 頁）`, 'success');
      }
    } catch (re) {
      console.error('=== Search render error ===', re);
      const empty = document.getElementById('searchEmpty');
      if (empty) {
        empty.style.display = 'flex';
        empty.querySelector('h3').textContent = '顯示結果失敗: ' + (re.message || re);
      }
    }
    switchTab('search');
    updateTabCounts();
    loadKwList();

    if (page === 1 && !cache.loading && cache.tokens[2]) {
      cache.loading = true;
      fetchRemainingPages(keyword, 2, cache.tokens[2]);
    }
  } catch (e) {
    console.error('=== Search rejected ===', e && e.message, e && e.stack);
    showToast('搜尋失敗: ' + (e.message || String(e)), 'error');
  } finally {
    if (btn) {
      btn.classList.remove('loading');
      btn.disabled = false;
    }
  }
}

window.doSearch = doSearch;

// Persist the search cache (all fetched pages + tokens + current page) so a
// reopened app restores the full 6-page list, not just page 1.
function saveSearchCache() {
  const kw = state.lastKeyword;
  const cache = state.searchCache[kw];
  if (!kw || !cache) return;
  const page = state.searchPage || 1;
  const secEl = document.getElementById('searchSection');
  try {
    localStorage.setItem('ytgo_last_results', JSON.stringify({
      keyword: kw,
      page,
      total_pages: state.searchTotalPages || 1,
      total: cache.total || 0,
      pages: cache.pages || {},
      tokens: cache.tokens || {},
      videos: (cache.pages[page] || []).slice(),
      scroll: secEl ? (secEl.scrollTop || 0) : 0,
    }));
  } catch (e) {}
}
// Also persist on close so the exact page/scroll state survives a restart.
window.addEventListener('pagehide', saveSearchCache);
window.addEventListener('beforeunload', saveSearchCache);

// 背景靜默抓取第 2~6 頁 (共 180 筆)
async function fetchRemainingPages(keyword, page, pageToken) {
  const cache = state.searchCache[keyword];
  if (!cache || page > 6) {
    if (cache) cache.loading = false;
    return;
  }
  try {
    const res = await mygo.call('SearchService.Search', keyword, page, pageToken);
    if (!res || !res.results) {
      cache.loading = false;
      return;
    }
    cache.pages[page] = res.results;
    if (res.next_token) cache.tokens[page + 1] = res.next_token;
    cache.total = res.total || cache.total;
    // 背景抓取途中也同步總頁數，避免 state.searchTotalPages 卡在 1 導致排序只處理第 1 頁
    state.searchTotalPages = Math.min(Math.ceil((cache.total || 0) / 30), 6);
    saveSearchCache(); // persist each fetched page so a close mid-fill still saves progress
    updateSortBtnState();

    if (state.view === 'search' && state.lastKeyword === keyword) {
      renderSearchPager(state.searchPage, 6, cache.total);
    }
    if (page < 6 && res.next_token) {
      await fetchRemainingPages(keyword, page + 1, res.next_token);
    } else {
      cache.loading = false;
      if (state.view === 'search' && state.lastKeyword === keyword) {
        renderSearchPager(state.searchPage, 6, cache.total);
      }
    }
  } catch (e) {
    console.warn('背景抓取第', page, '頁失敗:', e);
    cache.loading = false;
  }
}

// Search pager
function updatePageIndicator(page, totalPages, total) {
  const ind = document.getElementById('pageIndicator');
  if (!ind) return;
  if (totalPages && totalPages > 1) {
    ind.style.display = 'inline-flex';
    document.getElementById('piNow').textContent = page;
    document.getElementById('piTotal').textContent = totalPages;
    const c = document.getElementById('piCount');
    if (c) c.textContent = total ? (total + ' 筆') : '';
  } else {
    ind.style.display = 'none';
  }
}

function renderSearchPager(page, totalPages, total) {
  const pager = document.getElementById('searchPager');
  if (!pager) return;
  const cache = state.searchCache[state.lastKeyword];
  const displayPages = 6;
  pager.style.display = 'flex';

  const nums = document.getElementById('pageNums');
  let html = '';
  for (let p = 1; p <= displayPages; p++) {
    const cached = cache && cache.pages[p] && cache.pages[p].length > 0;
    const loading = cache && cache.loading && !cached;
    html += `<button class="pager-num ${p === page ? 'active' : ''} ${loading ? 'loading' : ''}" data-page="${p}">${p}</button>`;
  }
  nums.innerHTML = html;
  nums.querySelectorAll('.pager-num').forEach(btn => {
    btn.addEventListener('click', () => {
      const targetPage = parseInt(btn.dataset.page, 10);
      const kw = state.lastKeyword;
      const c = state.searchCache[kw];
      if (c && c.pages[targetPage]) {
        state.videos = c.pages[targetPage];
        state.searchPage = targetPage;
        // 排序狀態保留：點擊分頁時不重設 searchSort，讓第 2～6 頁也顯示已排序的結果
        renderVideoGrid('searchGrid', c.pages[targetPage]);
        renderSearchPager(targetPage, 6, c.total);
        updatePageIndicator(targetPage, 6, c.total);
        saveSession();
        saveSearchCache();
      } else if (c && c.tokens[targetPage]) {
        doSearch(kw, targetPage, c.tokens[targetPage]);
      }
    });
  });

  document.getElementById('pagePrev').disabled = page <= 1;
  document.getElementById('pageNext').disabled = page >= displayPages;
  const tc = document.getElementById('pageTotalCount');
  if (tc) tc.textContent = total ? (total + ' 筆結果') : '';
}

// 將所有已快取的搜尋結果（最多 6 頁 × 30 = 180 筆）依發布時間
// 降序（最新優先）重新排列，並重新分頁（30 筆/頁）後再渲染。
function sortVideosByPublished() {
  const kw = state.lastKeyword;
  if (!kw) {
    showToast('請先搜尋關鍵字', 'info');
    return;
  }
  const cache = state.searchCache[kw];
  if (!cache) {
    showToast('尚無搜尋結果可排序', 'info');
    return;
  }
  // 檢查所有實際頁面是否都已載入完畢（最多 6 頁）
  const allPages = [];
  for (let p = 1; p <= 6; p++) {
    const page = cache.pages[p];
    if (!page || page.length === 0) {
      showToast('需等待 6 個頁面都載入完畢後再進行最新排序', 'warning');
      return;
    }
    allPages.push(...page);
  }
  // 依 published_at 降序（越新越前面）；無發布時間的排在最後
  allPages.sort((a, b) => {
    const ta = a.published_at ? new Date(a.published_at).getTime() : NaN;
    const tb = b.published_at ? new Date(b.published_at).getTime() : NaN;
    if (isNaN(ta) && isNaN(tb)) return 0;
    if (isNaN(ta)) return 1;
    if (isNaN(tb)) return -1;
    return tb - ta;
  });
  // 重新切分：每頁 30 筆，共 6 頁，並把結果蓋回 Cache（第 1～6 頁都會被覆寫）
  const perPage = 30;
  const newPages = {};
  for (let p = 1; p <= 6; p++) {
    const start = (p - 1) * perPage;
    const end = start + perPage;
    newPages[p] = allPages.slice(start, end);
  }
  cache.pages = newPages;
  state.videos = newPages[1] || [];
  state.searchPage = 1;
  state.searchSort = 'published';
  renderVideoGrid('searchGrid', newPages[1] || []);
  renderSearchPager(1, 6, cache.total || 0);
  updatePageIndicator(1, 6, cache.total || 0);
  saveSession();
  saveSearchCache();
  showToast('已依發布時間排序 ' + allPages.length + ' 筆影片（最新優先）', 'success');
}

// 根據快取頁面載入狀態，更新「發布時間最近」按鈕的啟用/禁用（亮起/暗淡）。
// 只有當全部實際頁面都載入完畢，按鈕才會亮起可點擊。
function updateSortBtnState() {
  const btn = document.getElementById('sortPublishedBtn');
  if (!btn) return;
  const kw = state.lastKeyword;
  if (!kw) { btn.disabled = true; btn.classList.remove('sort-ready'); return; }
  const cache = state.searchCache[kw];
  if (!cache) { btn.disabled = true; btn.classList.remove('sort-ready'); return; }
  const totalPages = Math.min(state.searchTotalPages || 1, 6);
  for (let p = 1; p <= totalPages; p++) {
    const page = cache.pages[p];
    if (!page || page.length === 0) { btn.disabled = true; btn.classList.remove('sort-ready'); return; }
  }
  btn.disabled = false;
  btn.classList.add('sort-ready');
}

function pagerWindowStart(page) {
  return ((Math.ceil(page / 6) - 1) * 6) + 1;
}

function bindSearchPager() {
  document.getElementById('pagePrev').addEventListener('click', () => {
    if (!state.lastKeyword) return;
    const target = Math.max(1, pagerWindowStart(state.searchPage) - 6);
    if (target !== state.searchPage) doSearch(state.lastKeyword, target);
  });
  document.getElementById('pageNext').addEventListener('click', () => {
    if (!state.lastKeyword) return;
    const target = Math.min(state.searchTotalPages, pagerWindowStart(state.searchPage) + 6);
    if (target !== state.searchPage) doSearch(state.lastKeyword, target);
  });
}

// Channel view (click a channel name to browse their videos)
function setChannelHeaderCounts(subscribers, videos) {
  const el = document.getElementById('upFollower');
  if (!el || !state.channelId) return;
  state.channelInfoCache = state.channelInfoCache || {};
  if (subscribers) state.channelInfoCache.subscribers = subscribers;
  if (videos) state.channelInfoCache.videos = videos;
  const s = Number(state.channelInfoCache.subscribers || 0);
  const v = Number(state.channelInfoCache.videos || 0);
  el.textContent = (s ? s.toLocaleString() : '—') + ' 訂閱 · ' + (v ? v.toLocaleString() : '—') + ' 影片';
}

async function openChannel(channelId, startPage = 1, origin = 'search') {
  if (!channelId) return;
  state.view = 'channel';
  state.channelOrigin = origin || 'search';
  state.channelId = channelId;
  state.channelInfoCache = null;
  state.channelPage = startPage;
  state.channelTotalPages = 1;
  switchTab('search');

  document.getElementById('upChannelView').style.display = 'block';
  document.getElementById('searchGrid').style.display = 'none';
  document.getElementById('searchEmpty').style.display = 'none';
  document.getElementById('searchPager').style.display = 'none';
  const sh = document.querySelector('#searchSection .section-header');
  if (sh) sh.style.display = 'none';

  document.getElementById('upName').textContent = '載入中...';
  document.getElementById('upFollower').textContent = '';
  document.getElementById('upSign').textContent = '';
  document.getElementById('upSign').style.display = 'none';
  document.getElementById('upFace').removeAttribute('src');
  document.getElementById('upPager').style.display = 'none';
  const upInd = document.getElementById('upPageIndicator');
  if (upInd) upInd.style.display = 'none';
  document.getElementById('upGrid').innerHTML = '';
  refreshChannelSubBtn();

  mygo.call('SearchService.GetChannelInfo', channelId).then(info => {
    if (state.channelId !== channelId) return;
    state.channelInfoCache = info;
    document.getElementById('upName').textContent = info.name || ('頻道 ' + channelId);
    setChannelHeaderCounts(info.subscribers || 0, info.videoCount || 0);
    const signEl = document.getElementById('upSign');
    if (info.description) {
      signEl.textContent = info.description;
      signEl.style.display = '';
    }
    if (info.avatar) document.getElementById('upFace').src = info.avatar;
  }).catch(() => {
    if (state.channelId === channelId) document.getElementById('upName').textContent = '頻道 ' + channelId;
  });

  await loadChannelPage(startPage);
}

async function loadChannelPage(page) {
  const channelId = state.channelId;
  try {
    const p = await mygo.call('SearchService.GetChannelVideosPaged', channelId, page);
    if (state.channelId !== channelId) return;
    state.channelPage = p.page;
    state.channelTotalPages = p.total_pages || 1;
    if (p.total) setChannelHeaderCounts(0, p.total);
    renderVideoGrid('upGrid', p.results);
    renderChannelPager(p.page, state.channelTotalPages);
    saveSession();
  } catch (e) {
    showToast('載入頻道影片失敗: ' + (e.message || String(e)), 'error');
  }
}

function renderChannelPager(page, totalPages) {
  const pager = document.getElementById('upPager');
  const indicator = document.getElementById('upPageIndicator');
  if (!pager) return;
  if (!totalPages || totalPages <= 1) {
    pager.style.display = 'none';
    if (indicator) indicator.style.display = 'none';
    return;
  }
  pager.style.display = 'flex';
  if (indicator) {
    indicator.style.display = '';
    document.getElementById('upPiNow').textContent = page;
    document.getElementById('upPiTotal').textContent = totalPages;
  }
  const nums = document.getElementById('upPageNums');
  const start = pagerWindowStart(page);
  const end = Math.min(totalPages, start + 5);
  let html = '';
  for (let p = start; p <= end; p++) {
    html += `<button class="pager-num ${p === page ? 'active' : ''}" data-page="${p}">${p}</button>`;
  }
  nums.innerHTML = html;
  nums.querySelectorAll('.pager-num').forEach(btn => {
    btn.addEventListener('click', () => loadChannelPage(parseInt(btn.dataset.page, 10)));
  });
  document.getElementById('upPagePrev').disabled = start <= 1;
  document.getElementById('upPageNext').disabled = end >= totalPages;
}

function leaveChannel(goToOrigin = false) {
  const origin = state.channelOrigin || 'search';
  state.view = 'search';
  state.channelId = null;
  document.getElementById('upChannelView').style.display = 'none';
  document.getElementById('searchGrid').style.display = '';
  document.getElementById('searchPager').style.display = (state.searchTotalPages > 1) ? 'flex' : 'none';
  const sh = document.querySelector('#searchSection .section-header');
  if (sh) sh.style.display = '';
  setSearchKeywordLabel(state.lastKeyword);
  if (!goToOrigin) return;
  if (origin === 'subscriptions') {
    switchTab('subscriptions');
    return;
  }
  switchTab('search');
  if (!state.videos || !state.videos.length) restoreCachedResults();
  else renderVideoGrid('searchGrid', state.videos);
  if (state.lastKeyword) doSearch(state.lastKeyword, state.searchPage || 1);
}

function isChannelSubscribed(channelId) {
  return (state.subscriptions || []).some(s => s.channel_id === channelId);
}

function refreshChannelSubBtn() {
  const btn = document.getElementById('upSubBtn');
  if (!btn || !state.channelId) return;
  const subbed = isChannelSubscribed(state.channelId);
  btn.textContent = subbed ? '✓ 已訂閱' : '＋ 訂閱';
  btn.classList.toggle('subscribed', subbed);
}

async function toggleChannelSub() {
  const channelId = state.channelId;
  if (!channelId) return;
  const subbed = isChannelSubscribed(channelId);
  try {
    if (subbed) {
      await mygo.call('SubscriptionService.RemoveSubscription', channelId);
      showToast('已取消訂閱', 'success');
    } else {
      await mygo.call('SubscriptionService.AddSubscription', channelId);
      showToast('已加入 APP 訂閱', 'success');
    }
    await loadSubscriptions();
    refreshChannelSubBtn();
  } catch (e) {
    showToast((subbed ? '取消訂閱失敗: ' : '訂閱失敗: ') + e.message, 'error');
  }
}

function bindChannel() {
  document.getElementById('upBackBtn').addEventListener('click', () => leaveChannel(true));
  document.getElementById('upSubBtn').addEventListener('click', toggleChannelSub);
  document.getElementById('upPagePrev').addEventListener('click', () => {
    if (!state.channelId) return;
    const target = Math.max(1, pagerWindowStart(state.channelPage) - 6);
    if (target !== state.channelPage) loadChannelPage(target);
  });
  document.getElementById('upPageNext').addEventListener('click', () => {
    if (!state.channelId) return;
    const target = Math.min(state.channelTotalPages, pagerWindowStart(state.channelPage) + 6);
    if (target !== state.channelPage) loadChannelPage(target);
  });
}

// Keyword history dropdown
let kwList = [];
async function loadKwList() {
  try {
    kwList = await mygo.call('HistoryService.GetKeywordHistory');
    if (!Array.isArray(kwList)) kwList = [];
  } catch (e) { kwList = []; }
}

function renderKwDropdown() {
  const dd = document.getElementById('keywordDropdown');
  const input = document.getElementById('searchInput');
  const f = (input.value || '').trim().toLowerCase();
  const items = f ? kwList.filter(k => (k.keyword || '').toLowerCase().includes(f)) : kwList;
  if (!items.length) { dd.style.display = 'none'; return; }

  const clock = '<svg class="kw-lead" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>';
  const x = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
  const trash = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/></svg>';

  dd.innerHTML = items.map(k => `
    <div class="kw-item" data-kw="${escapeHtml(k.keyword)}">
      ${clock}<span class="kw-text">${escapeHtml(k.keyword)}</span>
      <button class="kw-x" data-kw="${escapeHtml(k.keyword)}" title="移除">${x}</button>
    </div>`).join('') +
    `<div class="kw-clear" id="kwClearAll">${trash} 清除全部搜尋記錄</div>`;
  dd.style.display = 'block';

  dd.querySelectorAll('.kw-item').forEach(el => {
    el.addEventListener('click', (e) => {
      if (e.target.closest('.kw-x')) return;
      input.value = el.dataset.kw;
      hideKwDropdown();
      doSearch(el.dataset.kw);
    });
  });
  dd.querySelectorAll('.kw-x').forEach(btn => {
    btn.addEventListener('click', async (e) => {
      e.stopPropagation();
      try { await mygo.call('HistoryService.RemoveKeywordHistory', btn.dataset.kw); } catch (err) {}
      await loadKwList();
      renderKwDropdown();
    });
  });
  const clearAll = document.getElementById('kwClearAll');
  if (clearAll) {
    clearAll.addEventListener('click', async () => {
      try { await mygo.call('HistoryService.ClearKeywordHistory'); } catch (err) {}
      kwList = [];
      hideKwDropdown();
    });
  }
}

function showKwDropdown() { renderKwDropdown(); }
function hideKwDropdown() {
  const dd = document.getElementById('keywordDropdown');
  if (dd) dd.style.display = 'none';
}

function updateSearchClear() {
  const input = document.getElementById('searchInput');
  const btn = document.getElementById('searchClearBtn');
  if (!input || !btn) return;
  btn.style.display = input.value ? 'flex' : 'none';
}

function clearSearchInput() {
  const input = document.getElementById('searchInput');
  if (!input) return;
  input.value = '';
  input.focus();
  updateSearchClear();
  // Expanding the history dropdown (all recent keywords) on clear.
  loadKwList().then(() => {
    renderKwDropdown();
    // keep the X hidden now that the input is empty
    updateSearchClear();
  });
}

function bindKwDropdown() {
  const input = document.getElementById('searchInput');
  const openDd = async () => { await loadKwList(); renderKwDropdown(); updateSearchClear(); };
  input.addEventListener('focus', openDd);
  input.addEventListener('click', openDd); // re-click an already-focused box still opens it
  input.addEventListener('input', () => { renderKwDropdown(); updateSearchClear(); });
  input.addEventListener('blur', () => setTimeout(hideKwDropdown, 150));
  document.addEventListener('click', (e) => {
    if (!e.target.closest('.kw-dropdown') && !e.target.closest('#searchInput') && !e.target.closest('#searchClearBtn')) hideKwDropdown();
  });
  const clearBtn = document.getElementById('searchClearBtn');
  if (clearBtn) clearBtn.addEventListener('click', clearSearchInput);
}

// Render video grid
const THUMB_ATTRS = 'referrerpolicy="no-referrer" loading="lazy"';
function cleanTitle(t) {
  return (t || '').replace(/<\/?em[^>]*>/g, '');
}

function formatPubDate(ts) {
  if (!ts) return '';
  const d = new Date(ts);
  if (isNaN(d.getTime()) || d.getFullYear() < 1970) return '';
  return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
}

function renderVideoGrid(containerId, videos) {
  const container = document.getElementById(containerId);
  const empty = document.getElementById(containerId.replace('Grid', 'Empty'));
  window.__currentVideoList = Array.isArray(videos) ? videos : [];
  if (!videos || videos.length === 0) {
    container.innerHTML = '';
    if (empty) empty.style.display = 'flex';
    return;
  }
  if (empty) empty.style.display = 'none';
  container.innerHTML = videos.map((v, i) => {
    let cover = v.cover;
    if (cover && cover.startsWith('//')) cover = 'https:' + cover;
    let avatar = v.cover;
    if (avatar && avatar.startsWith('//')) avatar = 'https:' + avatar;
    const title = cleanTitle(v.title);
    return `
    <article class="video-card" data-index="${i}" tabindex="0" role="button" aria-label="${escapeHtml(title)}">
      <div class="video-thumb">
        <img src="${escapeHtml(cover)}" alt="" ${THUMB_ATTRS} onerror="this.style.display='none'">
        <span class="duration-badge">${escapeHtml(v.duration || '')}</span>
        <button class="ai-sum-badge" data-sum-index="${i}" title="${escapeHtml(i18n.t('summary.badge'))}">${escapeHtml(i18n.t('summary.badge'))}</button>
      </div>
      <div class="video-info">
        <h3 class="video-title">${escapeHtml(title)}</h3>
        <div class="video-meta">
          <span class="video-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg> ${(v.view_count || v.view || 0).toLocaleString()}</span>
          ${(v.like_count || 0) > 0 ? `<span class="video-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z"/></svg> ${v.like_count.toLocaleString()}</span>` : ''}
          ${formatPubDate(v.published_at) ? `<span class="video-meta-item" title="發布日期"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/></svg> ${formatPubDate(v.published_at)}</span>` : ''}
        </div>
        <div class="video-up" data-channel-id="${v.channel_id}">
          <img class="video-up-avatar" src="${escapeHtml(avatar)}" alt="" ${THUMB_ATTRS} onerror="this.style.visibility='hidden'">
          <span class="video-up-name">${escapeHtml(v.channel_name)}</span>
        </div>
      </div>
    </article>
    `;
  }).join('');
  container.querySelectorAll('.video-card').forEach(card => {
    const v = videos[parseInt(card.dataset.index)];
    const ch = card.querySelector('.video-up');
    if (ch) ch.addEventListener('click', (e) => {
      e.stopPropagation();
      openChannel(ch.dataset.channelId);
    });
    const badge = card.querySelector('.ai-sum-badge');
    if (badge) badge.addEventListener('click', (e) => {
      e.stopPropagation();
      openSummary(v);
    });
    card.addEventListener('click', () => playVideo(v));
    card.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); } });
  });
}

// AI Summary
// setupSummaryHero renders the video header (thumb, title, chips) for the
// 總結 page without switching tabs or calling the service.
function setupSummaryHero(video) {
  const meta = document.getElementById('summaryMeta');
  if (!meta) return;
  const title = cleanTitle(video.title || '');
  const chipDate = formatPubDate(video.published_at);
  meta.innerHTML = `
    ${video.cover ? `<div class="summary-hero-thumb"><img src="${escapeHtml(video.cover)}" alt="" ${THUMB_ATTRS} onerror="this.parentElement.style.display='none'"></div>` : ''}
    <div class="summary-hero-body">
      <p class="summary-hero-kicker">${escapeHtml(i18n.t('summary.title'))}</p>
      <h1 class="summary-hero-title">${escapeHtml(title || (video.video_id ? '#' + video.video_id : i18n.t('summary.title')))}</h1>
      <div class="summary-hero-chips">
        ${video.channel_name ? `<span class="chip"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="8" r="4"/><path d="M4 21v-1a8 8 0 0 1 16 0v1"/></svg>${escapeHtml(video.channel_name)}</span>` : ''}
        ${video.duration ? `<span class="chip"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/></svg>${escapeHtml(video.duration)}</span>` : ''}
        ${chipDate ? `<span class="chip"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="17" rx="2"/><path d="M8 2v4M16 2v4M3 10h18"/></svg>${escapeHtml(chipDate)}</span>` : ''}
      </div>
    </div>`;
}

// renderSummaryResult fills the content / timing / footer areas of the 總結
// page from a Summarize or LastSummary result.
function renderSummaryResult(r, video) {
  const content = document.getElementById('summaryContent');
  const footer = document.getElementById('summaryFooter');
  const timing = document.getElementById('summaryTiming');
  const text = (r && r.text) ? r.text : (typeof r === 'string' ? r : '');
  state.summaryLastText = text;
  if (content) {
    content.className = 'summary-content';
    content.innerHTML = renderMarkdown(text);
  }
  if (timing) {
    const secs = r && r.elapsed_ms != null ? (r.elapsed_ms / 1000).toFixed(1) : '';
    if (r && r.cached) {
      timing.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M13 2 3 14h8l-1 8 10-12h-8l1-8z"/></svg>${escapeHtml(i18n.t('summary.cached_hit'))}（${escapeHtml(i18n.t('summary.elapsed'))} <b>${secs}</b> ${escapeHtml(i18n.t('summary.seconds'))}）`;
    } else if (secs !== '') {
      timing.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/></svg>${escapeHtml(i18n.t('summary.elapsed'))} <b>${secs}</b> ${escapeHtml(i18n.t('summary.seconds'))}`;
    }
  }
  if (footer) {
    const bits = [];
    if (r && r.model) bits.push(`<span>${escapeHtml(i18n.t('summary.by_model'))} <b>${escapeHtml(r.model)}</b></span>`);
    if (r && r.generated_at) bits.push(`<span>${escapeHtml(i18n.t('summary.generated_at'))} <b>${escapeHtml(r.generated_at)}</b></span>`);
    footer.innerHTML = bits.join('');
  }
}

function openSummary(video) {
  if (!video || !video.video_id) return;
  state.currentSummaryVideo = video;
  state.summaryCleared = false;
  state.summaryBackTab = state.currentTab || 'search';
  switchTab('summary');

  setupSummaryHero(video);
  const timing = document.getElementById('summaryTiming');
  const footer = document.getElementById('summaryFooter');
  const content = document.getElementById('summaryContent');
  if (timing) timing.innerHTML = '';
  if (footer) footer.innerHTML = '';
  if (content) {
    content.className = 'summary-content';
    content.innerHTML = '<div class="sk w40"></div><div class="sk w70"></div><div class="sk w70"></div><div class="sk w40"></div><div class="sk w70"></div><div class="sk w40"></div>';
  }
  mygo.call('SummaryService.Summarize', {
    video_id: video.video_id,
    title: cleanTitle(video.title || ''),
    channel: video.channel_name || '',
    duration: video.duration || '',
    published: formatPubDate(video.published_at || ''),
    cover: video.cover || '',
  }).then(r => {
    state.summaryCleared = false;
    stopSpeaking();
    renderSummaryResult(r, video);
  }).catch(e => {
    if (content) {
      content.className = 'summary-content';
      content.innerHTML = `<div class="summary-error-card">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
        <div><strong>${escapeHtml(i18n.t('summary.error_title'))}</strong><br>${escapeHtml(e.message || String(e))}<br><span style="color:var(--fg-muted);font-size:14px">${escapeHtml(i18n.t('summary.need_config'))}</span></div>
      </div>`;
    }
    if (timing) timing.innerHTML = '';
    if (footer) footer.innerHTML = '';
    state.summaryLastText = '';
    showToast('AI 總結失敗: ' + (e.message || String(e)), 'error', 8000);
  });
}

// restoreLastSummary loads the most recent cached AI summary (across all
// videos) so the 總結 page shows it instead of a blank slate — e.g. right
// after the app starts.
let lastSummaryRestoring = false;
async function restoreLastSummary() {
  if (state.currentSummaryVideo && state.summaryLastText) return;
  if (lastSummaryRestoring) return;
  lastSummaryRestoring = true;
  try {
    const last = await mygo.call('SummaryService.LastSummary');
    if (!last || !last.video_id) return;
    const video = {
      video_id: last.video_id,
      title: last.title || '',
      channel_name: last.channel || '',
      duration: last.duration || '',
      published_at: last.published || '',
      cover: last.cover || '',
    };
    state.currentSummaryVideo = video;
    setupSummaryHero(video);
    renderSummaryResult(last, video);
    // Older summaries were written without video info: fetch it once, let
    // Go persist it into the meta file, and re-render the hero with the
    // full thumbnail / title / chips.
    if (!video.title || !video.cover) {
      try {
        const enriched = await mygo.call('SummaryService.EnrichSummary', last.video_id);
        if (enriched && enriched.video_id === last.video_id) {
          const v2 = {
            video_id: enriched.video_id,
            title: enriched.title || video.title,
            channel_name: enriched.channel || video.channel_name,
            duration: enriched.duration || video.duration,
            published_at: enriched.published || video.published_at,
            cover: enriched.cover || video.cover,
          };
          state.currentSummaryVideo = v2;
          setupSummaryHero(v2);
        }
      } catch (e) {
        console.warn('summary hero enrich failed:', e);
      }
    }
  } catch (e) {
    console.warn('LastSummary restore failed:', e);
  } finally {
    lastSummaryRestoring = false;
  }
}

// doRegen clears the cache first so a fresh generation happens even when a
// cached summary exists, then re-opens the summary page.
async function doRegen() {
  const v = state.currentSummaryVideo;
  if (!v) return;
  try {
    await mygo.call('SummaryService.ClearSummary', v.video_id);
  } catch (e) { /* clearing is best-effort; regeneration still works */ }
  openSummary(v);
}

// doClear only wipes the cache — it shows a cleared state and waits for the
// user to press "再次總結" explicitly.
async function doClear() {
  const v = state.currentSummaryVideo;
  if (!v) return;
  try {
    await mygo.call('SummaryService.ClearSummary', v.video_id);
  } catch (e) {
    showToast(e.message || String(e), 'error');
    return;
  }
  state.summaryCleared = true;
  const content = document.getElementById('summaryContent');
  const footer = document.getElementById('summaryFooter');
  const timing = document.getElementById('summaryTiming');
  if (content) {
    content.className = 'summary-content';
    content.innerHTML = `<div class="summary-cleared-card">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2m3 0v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M10 11v6M14 11v6"/></svg>
      <p><strong>${escapeHtml(i18n.t('summary.cleared_title'))}</strong><br>${escapeHtml(i18n.t('summary.cleared_desc'))}</p>
      <button class="btn btn-primary" id="summaryRegenCta">${escapeHtml(i18n.t('summary.regen'))}</button>
    </div>`;
    const cta = document.getElementById('summaryRegenCta');
    if (cta) cta.addEventListener('click', doRegen);
  }
  if (footer) footer.innerHTML = '';
  if (timing) timing.innerHTML = '';
  stopSpeaking();
  state.summaryLastText = '';
  showToast(i18n.t('summary.cleared'), 'success');
}

// ===== Read-aloud: Edge TTS neural voices, system-voice fallback =====
let summaryAudio = null;
let speechQueued = 0;
let speechToken = 0; // bumped on stop; in-flight callbacks check their token
let cachedVoices = [];
let ttsSegs = [];
let ttsIndex = 0;
let ttsPaused = false;
let ttsReady = false;
let ttsTimelineTimer = null;
let ttsSynthTextKey = '';
let ttsSeeking = false;

// WebView2 (Edge) exposes Microsoft's free "Online (Natural)" neural voices
// to speechSynthesis on Windows; prefer those when available. Voices load
// asynchronously, so cache them on voiceschanged too.
if ('speechSynthesis' in window) {
  const loadVoices = () => { cachedVoices = window.speechSynthesis.getVoices() || []; };
  loadVoices();
  window.speechSynthesis.onvoiceschanged = loadVoices;
}

function pickVoice(lang) {
  const voices = cachedVoices.length ? cachedVoices : ((window.speechSynthesis && window.speechSynthesis.getVoices()) || []);
  if (!voices.length) return null;
  const base = lang.split('-')[0];
  const isNatural = v => /natural|online/i.test(v.name || '');
  return voices.find(v => isNatural(v) && v.lang === lang) ||
    voices.find(v => isNatural(v) && v.lang && v.lang.startsWith(base)) ||
    voices.find(v => v.lang === lang) ||
    voices.find(v => v.lang && v.lang.startsWith(base)) ||
    voices.find(v => v.default) || null;
}

function summaryLangCode() {
  return (state.config && state.config.summary_lang) || 'zh-Hant';
}

function summaryVoiceLang() {
  const l = (state.config && state.config.summary_lang) || 'zh-Hant';
  return { 'zh-Hant': 'zh-TW', 'zh-Hans': 'zh-CN', en: 'en-US', ja: 'ja-JP' }[l] || 'zh-TW';
}

// ttsVoiceCatalog mirrors the Go voiceCatalog (internal/tts) so the 朗讀聲線
// dropdown still populates if the Go call is unavailable.
const ttsVoiceCatalog = {
  'zh-Hant': [
    { id: 'zh-CN-YunyangNeural', label: '雲揚（男）' },
    { id: 'zh-TW-YunJheNeural', label: '雲嘉（男·台）' },
    { id: 'zh-TW-HsiaoChenNeural', label: '曉萱（女·台，最穩定）' },
    { id: 'zh-TW-HsiaoYuNeural', label: '曉铃（女·台）' },
    { id: 'zh-CN-YunxiNeural', label: '雲希（女）' },
  ],
  'zh-Hans': [
    { id: 'zh-CN-YunyangNeural', label: '雲揚（男）' },
    { id: 'zh-CN-YunxiNeural', label: '雲希（女）' },
    { id: 'zh-TW-YunJheNeural', label: '雲嘉（男）' },
    { id: 'zh-TW-HsiaoChenNeural', label: '曉萱（女·台，最穩定）' },
  ],
  'en': [
    { id: 'en-US-GuyNeural', label: 'Guy（男）' },
    { id: 'en-US-AndrewNeural', label: 'Andrew（男）' },
    { id: 'en-US-ChrisNeural', label: 'Chris（男）' },
    { id: 'en-US-EmmaNeural', label: 'Emma（女）' },
  ],
  'ja': [
    { id: 'ja-JP-KeitaNeural', label: '圭太（男）' },
    { id: 'ja-JP-DaichiNeural', label: '大智（男）' },
    { id: 'ja-JP-ShokoNeural', label: '陽葵（女）' },
  ],
};

// fillTTSVoices refreshes the 朗讀聲線 dropdown with all narrator voices
// grouped by language (a voice can read any summary; Chinese voices are
// preferred for Chinese text). Keeps the selection when it still exists.
async function fillTTSVoices(lang, current) {
  const sel = document.getElementById('ttsVoice');
  if (!sel) return;
  sel.innerHTML = '';
  const autoOpt = document.createElement('option');
  autoOpt.value = 'auto';
  autoOpt.textContent = i18n.t('settings.tts_voice_auto');
  sel.appendChild(autoOpt);
  // Group order follows the summary language first, then the rest.
  const groupNames = { 'zh-Hant': '中文', 'zh-Hans': '中文', en: 'English', ja: '日本語' };
  const first = lang && groupNames[lang] ? lang : 'zh-Hant';
  const order = ['zh-Hant', 'zh-Hans', 'en', 'ja'];
  if (order.indexOf(first) >= 0) order.splice(order.indexOf(first), 1);
  order.unshift(first);
  const seen = new Set();
  for (const g of order) {
    const opts = ttsVoiceCatalog[g] || [];
    const group = document.createElement('optgroup');
    group.label = groupNames[g];
    for (const o of opts) {
      if (seen.has(o.id)) continue;
      seen.add(o.id);
      const el = document.createElement('option');
      el.value = o.id;
      el.textContent = o.label;
      group.appendChild(el);
    }
    if (group.children.length) sel.appendChild(group);
  }
  sel.value = (current && [...sel.options].some(op => op.value === current)) ? current : 'auto';
}

function stripMdForSpeech(md) {
  let s = String(md || '');
  // Narration skips the structure-diagram section and starts at the
  // 一句話總結 heading. The LLM output itself is untouched — only the
  // starting point and markdown markup are adjusted. If the heading is
  // missing (custom prompt), fall back to the full text.
  const re = /^#{1,6}[^\S\n]*(?:一句話|一句话)[^\S\n]*(?:總結|总结)/gm;
  let found = -1;
  for (const m of s.matchAll(re)) { found = m.index; break; }
  if (found >= 0) s = s.slice(found);
  return s
    .replace(/```[\s\S]*?```/g, ' ')            // fenced diagram blocks
    .replace(/^#{1,6}\s*/gm, '')                  // heading markers
    .replace(/^[\s]*[-*]\s+/gm, '')               // list bullets
    .replace(/^[\s]*\d+\s*[.)、．](?!\d)\s*/gm, '')            // numbered lists
    .replace(/\*\*?/g, '')                         // emphasis
    .replace(/[|├└┌┐┘┤─·]+/g, ' ')               // tree-drawing chars
    .replace(/\n+/g, '\n')
    .trim();
}

function setSpeakLabel(text) {
  const label = document.querySelector('#summarySpeakBtn span[data-i18n="summary.speak"]');
  if (label) label.textContent = text;
}

function resetSpeakBtn() { setSpeakLabel(i18n.t('summary.speak')); }

// updateSpeakBtnState toggles the visual "ready / not-ready" state of the
// read-aloud button.
function updateSpeakBtnState() {
  const btn = document.getElementById('summarySpeakBtn');
  if (!btn) return;
  if (ttsReady) {
    btn.classList.add('tts-ready');
    btn.title = i18n.t('summary.tts_ready');
  } else {
    btn.classList.remove('tts-ready');
    btn.title = state.summarySpeaking ? i18n.t('summary.speaking') : i18n.t('summary.tts_notready');
  }
}

// updateTimeline refreshes the seek slider + time labels during TTS playback.
function updateTimeline() {
  const seek = document.getElementById('ttsSeek');
  const cur = document.getElementById('ttsTimeCur');
  const tot = document.getElementById('ttsTimeTotal');
  if (!seek || !summaryAudio) return;
  let curSec = 0;
  for (let i = 0; i < ttsIndex; i++) curSec += ttsSegs[i] ? ttsSegs[i].dur : 0;
  const a = summaryAudio;
  curSec += a.currentTime || 0;
  let totalSec = 0;
  for (const s of ttsSegs) totalSec += s.dur || 0;
  seek.max = Math.max(totalSec, 0.1);
  seek.value = Math.min(curSec, totalSec);
  if (cur) cur.textContent = fmtTtsTime(curSec);
  if (tot) tot.textContent = fmtTtsTime(totalSec);
}

function fmtTtsTime(sec) {
  sec = Math.max(0, sec | 0);
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return m + ':' + String(s).padStart(2, '0');
}

function stopSpeaking() {
  if (summaryAudio) { summaryAudio.pause(); summaryAudio = null; }
  if (sapiActive || sapiPaused) {
    stopSapi();
  }
  if (sapiTimer) { clearInterval(sapiTimer); sapiTimer = null; }
  if (ttsTimelineTimer) { clearInterval(ttsTimelineTimer); ttsTimelineTimer = null; }
  ttsSegs = [];
  ttsIndex = 0;
  ttsPaused = false;
  ttsReady = false;
  if ('speechSynthesis' in window) window.speechSynthesis.cancel();
  speechQueued = 0;
  speechToken += 1;
  state.summarySpeaking = false;
  resetSpeakBtn();
  updateSpeakBtnState();
  const tl = document.getElementById('ttsTimeline');
  const pb = document.getElementById('summaryPauseBtn');
  if (tl) tl.style.display = 'none';
  if (pb) pb.style.display = 'none';
}

// sysSpeak reads text aloud with the OS's default voices (Web Speech API),
// queued in sentence chunks because Chromium stalls on very long utterances.
// `rate` is a speed multiplier (default 1.15, slightly fast).
function sysSpeak(text, token, rate) {
  const speed = parseFloat(rate) > 0 ? parseFloat(rate) : 1.15;
  if (!('speechSynthesis' in window)) {
    state.summarySpeaking = false;
    resetSpeakBtn();
    return;
  }
  const chunks = [];
  let buf = '';
  for (const part of text.split(/(?<=[。．！？!?；;\n])/)) {
    buf += part;
    if (buf.length > 260) { chunks.push(buf.trim()); buf = ''; }
  }
  if (buf.trim()) chunks.push(buf.trim());
  if (!chunks.length) return;

  const lang = summaryVoiceLang();
  const voice = pickVoice(lang);

  state.summarySpeaking = true;
  setSpeakLabel(i18n.t('summary.speaking'));
  speechQueued = chunks.length;
  chunks.forEach(chunk => {
    const u = new SpeechSynthesisUtterance(chunk);
    u.lang = lang;
    if (voice) u.voice = voice;
    u.rate = speed;
    const finish = () => {
      if (token !== speechToken) return;
      speechQueued -= 1;
      if (speechQueued <= 0) stopSpeaking();
    };
    u.onend = finish;
    u.onerror = finish;
    window.speechSynthesis.speak(u);
  });
}

function playNeural(b64, text, token, speed) {
  const a = new Audio('data:audio/mpeg;base64,' + b64);
  summaryAudio = a;
  state.summarySpeaking = true;
  setSpeakLabel(i18n.t('summary.speaking'));
  const done = () => {
    if (token !== speechToken) return;
    if (summaryAudio === a) summaryAudio = null;
    state.summarySpeaking = false;
    resetSpeakBtn();
  };
  a.onended = done;
  const fallBack = () => {
    if (token !== speechToken) return;
    if (summaryAudio === a) summaryAudio = null;
    sysSpeak(text, token, speed);
  };
  a.onerror = fallBack;
  a.play().catch(fallBack);
}

// splitForSpeech: split text into chunks. The FIRST chunk holds 300 CJK
// characters (counted by character, not bytes) so the first segment is
// long enough for the background prefetch of segment 2 to stay ahead;
// remaining chunks are ~400 CJK chars each.
function splitForSpeech(text) {
  const t = String(text || '').replace(/\s+/g, ' ').trim();
  if (!t) return [];
  const FIRST = 300;  // first chunk: 300 characters
  const REST = 400;   // subsequent chunks: 400 characters
  const PUNCT = /[。！？.!?；;]/g;

  // First chunk: exactly FIRST characters (hard cut).
  const chunks = [t.slice(0, FIRST).trim()];
  let rest = t.slice(FIRST).trim();

  // Remaining chunks: ~REST characters at sentence boundaries.
  while (rest.length > REST) {
    let cut = -1;
    const win = rest.slice(0, REST);
    for (const m of win.matchAll(PUNCT)) cut = m.index + 1;
    if (cut < REST / 3) cut = REST;
    chunks.push(rest.slice(0, cut).trim());
    rest = rest.slice(cut).trim();
  }
  if (rest) chunks.push(rest);
  return chunks;
}

// speakWithSystem reads the summary aloud with the Windows SAPI 5 engine —
// the "Online (Natural)" neural voices (default: Microsoft Yunyang Online
// Natural). Plays directly on the audio device: no mp3 synthesis,
// near-zero start latency.
//
// The full text is fed to SAPI in one call; the Go side splits it into
// sentence pieces internally (Stop() reliability). Pause/resume uses the
// timer-estimated elapsed time to find the next sentence boundary.
//
// This engine is fully independent from the Edge TTS 「朗讀」flow — it uses
// its own state and never touches state.summarySpeaking.
let sapiActive = false;       // SAPI read-aloud currently running
let sapiPaused = false;      // user paused it
let sapiText = '';           // full plain text of the current read-aloud
let sapiSpeed = 1.15;       // speed factor used for the active session
let sapiVoiceName = 'auto';
let sapiElapsed = 0;        // seconds of audio already played (for resume)
let sapiTimer = null;       // end-of-text timer (estimated duration)

function sapiEstSeconds(text, speed) {
  const cjk = (text.match(/[\u4e00-\u9fff]/g) || []).length;
  const other = text.length - cjk;
  // Empirically, the Online (Natural) SAPI proxy speaks Chinese at about
  // 3 chars/sec at 1.0× speed. CJK chars dominate; Latin/digits are much
  // faster (~14 chars/sec).
  return (cjk / 3 + other / 14) / (speed || 1.15);
}

// Next resume point: the end of the last sentence that should be finished.
function sapiResumeCut(text, elapsedSec, speed) {
  const targetChars = Math.floor(elapsedSec * 3 * (speed || 1.15));
  const PUNCT = /[。！？.!?；;\n]/g;
  let cut = -1;
  for (const m of text.slice(0, Math.min(targetChars + 60, text.length)).matchAll(PUNCT)) {
    cut = m.index + 1;
  }
  if (cut < targetChars * 0.5) cut = Math.min(targetChars, text.length);
  return text.slice(cut);
}

function sapiStopTimer() {
  if (sapiTimer) { clearTimeout(sapiTimer); sapiTimer = null; }
}

// 0.5 s tick to track elapsed seconds (for pause/resume only).
function sapiStartProgress() {
  // no-op: elapsed is tracked by the end-of-text timer instead
}

function sapiStopProgress() {
  // no-op
}

function sapiFinish() {
  sapiActive = false;
  sapiPaused = false;
  sapiElapsed = 0;
  sapiStopTimer();
  mygo.call('TTSService.SapiStop').catch(() => {});
}

function speakWithSystem() {
  // Toggle: pause / resume.
  if (sapiActive && sapiPaused) {
    // RESUME: re-speak from the last sentence boundary.
    sapiPaused = false;
    const rest = sapiResumeCut(sapiText, sapiElapsed, sapiSpeed);
    if (!rest.trim()) { sapiFinish(); return; }
    mygo.call('TTSService.SapiSpeak', rest, sapiVoiceName, String(sapiSpeed))
      .then(() => {
        if (!sapiActive) return;
        const est = sapiEstSeconds(rest, sapiSpeed);
        sapiStopTimer();
        sapiTimer = setTimeout(() => { if (sapiActive) sapiFinish(); }, est * 1000);
      })
      .catch(() => sapiFinish());
    return;
  }
  if (sapiActive) {
    // PAUSE: stop SAPI, remember progress.
    sapiPaused = true;
    sapiStopTimer();
    mygo.call('TTSService.SapiStop').catch(e => console.warn('SapiStop 失敗:', e));
    showToast('已暫停，再按「系統音」繼續', 'success');
    return;
  }
  // FRESH START.
  stopAllSpeech();
  const md = state.summaryLastText;
  const text = md ? stripMdForSpeech(md) : '';
  if (!text) { showToast(i18n.t('summary.speak_nothing'), 'warning'); return; }
  sapiSpeed = parseFloat((state.config && state.config.tts_speed) || '1.15') || 1.15;
  sapiVoiceName = (state.config && state.config.sapi_voice) || 'auto';
  sapiText = text;
  sapiElapsed = 0;
  sapiActive = true;
  sapiPaused = false;
  console.log('[sapi] 送出 SapiSpeak: ' + text.length + ' 字，前 200 字：' + text.slice(0, 200));
  mygo.call('TTSService.SapiSpeak', text, sapiVoiceName, String(sapiSpeed))
    .then(() => {
      if (!sapiActive) return;
      const est = sapiEstSeconds(text, sapiSpeed);
      sapiStopTimer();
      sapiTimer = setTimeout(() => { if (sapiActive) sapiFinish(); }, est * 1000);
    })
    .catch(e => {
      console.warn('SAPI 朗讀失敗，改用 Web Speech API：', e);
      showToast('Online 語音不可用，改用 Windows 系統音：' + e.message, 'warning');
      sapiActive = false;
      sysSpeak(text, speechToken, String(sapiSpeed));
    });
}

function stopSapi() {
  if (sapiActive) sapiFinish();
}

// One-stop: halt every voice source (Edge TTS segments, Web Speech API,
// SAPI Online-Natural) regardless of which engine is active.
function stopAllSpeech() {
  stopSpeaking();
  stopSapi();
}

async function speakSummary() {
  if (state.summarySpeaking) { stopSpeaking(); return; }
  const md = state.summaryLastText;
  const text = md ? stripMdForSpeech(md) : '';
  if (!text) { showToast(i18n.t('summary.speak_nothing'), 'warning'); return; }
  state.summaryLastSpeechText = text;
  const voice = (state.config && state.config.tts_voice) || 'auto';
  const speed = (state.config && state.config.tts_speed) || '1.15';
  const token = speechToken;
  const lang = summaryLangCode();
  state.summarySpeaking = true;
  ttsReady = false;
  ttsSynthTextKey = text;
  setSpeakLabel(i18n.t('summary.synth'));
  updateSpeakBtnState();

  // Split into chunks: first chunk is very short for fast synthesis,
  // rest are larger since they're synthesized in background.
  const chunks = splitForSpeech(text);
  if (!chunks.length) { stopSpeaking(); return; }

  // Step 1: synthesize the first chunk ONLY. (mygo calls are serialized on
  // the Go side, so calling two SynthesizeOne at once would make the first
  // .then() wait for BOTH — defeating the whole point of streaming.)
  mygo.call('TTSService.SynthesizeOne', chunks[0], lang, voice, speed)
    .then(seg => {
      if (token !== speechToken) return;

      ttsSegs = [{
        audio: new Audio('data:audio/mpeg;base64,' + seg.audio_base64),
        text: chunks[0],
        dur: (seg.duration_ms || 0) / 1000,
        cached: seg.cached
      }];
      ttsIndex = 0;
      ttsPaused = false;

      // UI setup
      const tl = document.getElementById('ttsTimeline');
      const pb = document.getElementById('summaryPauseBtn');
      if (tl) tl.style.display = 'flex';
      if (pb) pb.style.display = '';
      const seek = document.getElementById('ttsSeek');
      if (seek) seek.value = 0;

      // Step 2: start playing segment 1 immediately.
      playIndex(0, token, text, speed);

      // Step 3: NOW synthesize the remaining chunks in the background, one
      // by one. Because we start with chunk[1] the moment chunk[0] begins
      // playing, segment 2 is usually ready well before segment 1 ends.
      let chain = Promise.resolve();
      for (let idx = 1; idx < chunks.length; idx++) {
        const i = idx;
        chain = chain.then(() => {
          if (token !== speechToken) return;
          return mygo.call('TTSService.SynthesizeOne', chunks[i], lang, voice, speed)
            .then(s => {
              if (token !== speechToken) return;
              ttsSegs[i] = {
                audio: new Audio('data:audio/mpeg;base64,' + s.audio_base64),
                text: chunks[i],
                dur: (s.duration_ms || 0) / 1000,
                cached: s.cached
              };
            })
            .catch(e => {
              if (token !== speechToken) return;
              console.warn('Edge TTS chunk ' + (i + 1) + ' failed, skipping:', e);
            });
        });
      }
      chain.then(() => {
        if (token !== speechToken) return;
        ttsReady = true;
        updateSpeakBtnState();
      });

      // Start timeline updates
      if (ttsTimelineTimer) clearInterval(ttsTimelineTimer);
      ttsTimelineTimer = setInterval(updateTimeline, 250);
    })
    .catch(e => {
      if (token !== speechToken) return;
      console.warn('Edge TTS synthesize failed, falling back to system voice:', e);
      showToast(i18n.t('summary.neural_unavailable'), 'warning');
      sysSpeak(text, token, speed);
    });
}

function playIndex(i, token, text, speed) {
  if (token !== speechToken) return;
  if (i >= ttsSegs.length) {
    if (token === speechToken) {
      if (ttsTimelineTimer) { clearInterval(ttsTimelineTimer); ttsTimelineTimer = null; }
      const tl = document.getElementById('ttsTimeline');
      const pb = document.getElementById('summaryPauseBtn');
      if (tl) tl.style.display = 'none';
      if (pb) pb.style.display = 'none';
      summaryAudio = null;
      stopSpeaking();
    }
    return;
  }
  const seg = ttsSegs[i];
  // Segment may still be synthesizing in the background; wait a beat and
  // retry (bounded) so a slow or failed chunk never blocks playback.
  if (!seg || !seg.audio) {
    seg._retry = (seg && seg._retry) || 0;
    if (seg._retry < 40) {
      seg._retry++;
      setTimeout(() => playIndex(i, token, text, speed), 100);
      return;
    }
    // Too slow or failed — skip this segment and continue with the next one
    // so the rest of the read-aloud still plays.
    console.warn('TTS segment ' + (i + 1) + ' not ready after retries, skipping');
    playIndex(i + 1, token, text, speed);
    return;
  }
  ttsIndex = i;
  const a = seg.audio;
  summaryAudio = a;
  a.onended = () => { if (token === speechToken) playIndex(i + 1, token, text, speed); };
  a.onerror = () => { if (token !== speechToken) return; playIndex(i + 1, token, text, speed); };
  a.play().catch(() => {
    if (token === speechToken) { a.onended = null; playIndex(i + 1, token, text, speed); }
  });
  updateTimeline();
}

// toTree converts an indented markdown list (as emitted by the LLM inside the
// content-structure fence) into a box-drawing tree (├─ / └─ / │) so it reads as
// a real tree diagram rather than a flat bullet list.
function toTree(lines) {
  const items = [];
  for (const raw of lines) {
    const m = raw.match(/^(\s*)[-*]\s+(.*)$/);
    const text = m ? m[2].trim() : raw.trim();
    if (!text) continue;
    items.push({ depth: Math.floor((m ? m[1].length : 0) / 2), text });
  }
  if (!items.length) return [];
  const out = [];
  items.forEach((it, i) => {
    let prefix = '';
    for (let d = 0; d < it.depth; d++) {
      let hasNext = false;
      for (let j = i + 1; j < items.length; j++) {
        if (items[j].depth === d) { hasNext = true; break; }
        if (items[j].depth < d) break;
      }
      prefix += hasNext ? '│  ' : '   ';
    }
    if (it.depth > 0) {
      let isLast = true;
      for (let j = i + 1; j < items.length; j++) {
        if (items[j].depth === it.depth) { isLast = false; break; }
        if (items[j].depth < it.depth) break;
      }
      prefix += isLast ? '└─ ' : '├─ ';
    }
    out.push(prefix + it.text);
  });
  return out;
}

// renderMarkdown converts the small markdown subset the LLM summary uses
// (headings, fenced code, lists, blockquotes, emphasis) to safe HTML.
function renderMarkdown(md) {
  const esc = s => escapeHtml(s);
  const inline = s => esc(s)
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/(^|[^*])\*([^*\n]+)\*(?!\*)/g, '$1<em>$2</em>')
    .replace(/「[^「」]{1,120}?」/g, m => `<span class="kq">${m}</span>`);
  // Models sometimes glue section headings onto the end of a paragraph line
  // ("...極度脆弱。## 主要訴求"); force a line break before every heading that
  // is not already at line start so it renders as a heading.
  const lines = String(md || '')
    .replace(/\r\n/g, '\n')
    .replace(/(?<!\n)#{1,3} /g, '\n$&')
    .split('\n');
  const out = [];
  let list = null; // 'ul' | 'ol' | 'points'
  let pointNum = 0;
  let fence = false;
  let diagram = [];
  const closeList = () => {
    if (!list) return;
    out.push(list === 'points' ? '</ul>' : `</${list}>`);
    list = null;
  };
  for (const raw of lines) {
    if (/^```/.test(raw.trim())) {
      if (!fence) { closeList(); out.push('<pre class="summary-diagram"><code>'); diagram = []; fence = true; }
      else { for (const line of toTree(diagram)) out.push(esc(line)); out.push('</code></pre>'); fence = false; }
      continue;
    }
    if (fence) { diagram.push(raw); continue; }
    const t = raw.trim();
    if (/^###\s/.test(t)) { closeList(); out.push(`<h3>${inline(t.slice(4))}</h3>`); continue; }
    if (/^##\s/.test(t)) { closeList(); out.push(`<h2>${inline(t.slice(3))}</h2>`); continue; }
    if (/^#\s/.test(t)) { closeList(); out.push(`<h2>${inline(t.slice(2))}</h2>`); continue; }
    if (/^>\s?/.test(t)) { closeList(); out.push(`<blockquote>${inline(t.replace(/^>\s?/, ''))}</blockquote>`); continue; }
    const ul = t.match(/^[-*]\s+(.*)/);
    if (ul) {
      if (list !== 'ul') { closeList(); out.push('<ul>'); list = 'ul'; }
      out.push(`<li>${inline(ul[1])}</li>`);
      continue;
    }
    // Ordered list (重要內容等): render as custom numbered badges instead of
    // the browser's default 1. 2. 3. — sequential numbering is generated here
    // so even "1. / 1. / 1." LLM output shows 1, 2, 3.
    const ol = t.match(/^\d+\s*[.)、．](?!\d)\s*(.*)/);
    if (ol) {
      if (list !== 'points') { closeList(); out.push('<ul class="summary-points">'); list = 'points'; pointNum = 0; }
      pointNum++;
      out.push(`<li><span class="pt-num">${pointNum}</span><span class="pt-body">${inline(ol[1])}</span></li>`);
      continue;
    }
    // 空行不關閉 list：LLM 常在每個重點之間留空行，若在此 closeList，
    // 每個重點會變成獨立 <ul>，編號永遠從 1 開始（「都是第一點」）。
    if (t === '') continue;
    closeList();
    out.push(`<p>${inline(t)}</p>`);
  }
  closeList();
  if (fence) out.push('</code></pre>');
  return out.join('\n');
}

function escapeHtml(text) {
  const div = document.createElement('div');
  div.textContent = text;
  return div.innerHTML;
}

// History
async function loadHistory() {
  try {
    state.history = await mygo.call('HistoryService.GetWatchHistory');
    state.keywordHistory = await mygo.call('HistoryService.GetKeywordHistory');
    renderHistory();
    renderKeywordHistory();
    updateTabCounts();
  } catch (e) {
    showToast('載入歷史失敗: ' + e.message, 'error');
  }
}

function historyVideo(h) {
  return {
    video_id: h.video_id, title: h.title, cover: h.cover,
    channel_name: h.channel_name, channel_id: h.channel_id || '',
    duration: formatDuration(h.duration), page: h.page || 1,
    view_count: h.view_count || 0,
    like_count: h.like_count || 0,
    published_at: h.published_at || '',
  };
}

function renderHistory() {
  const container = document.getElementById('historyList');
  const empty = document.getElementById('historyEmpty');
  if (!state.history || state.history.length === 0) {
    container.innerHTML = '';
    window.__currentVideoList = [];
    empty.style.display = 'flex';
    return;
  }
  empty.style.display = 'none';
  window.__currentVideoList = state.history.map(historyVideo);
  container.innerHTML = state.history.map((h, i) => {
    const v = historyVideo(h);
    const pct = h.duration > 0 ? Math.min(100, h.progress / h.duration * 100) : 0;
    let cover = v.cover;
    if (cover && cover.startsWith('//')) cover = 'https:' + cover;
    let avatar = v.cover;
    if (avatar && avatar.startsWith('//')) avatar = 'https:' + avatar;
    const title = cleanTitle(v.title);
    return `
    <article class="video-card" data-index="${i}" tabindex="0" role="button" aria-label="${escapeHtml(title)}">
      <div class="video-thumb">
        <img src="${escapeHtml(cover)}" alt="" ${THUMB_ATTRS} onerror="this.style.display='none'">
        <span class="duration-badge">${escapeHtml(v.duration || '')}</span>
        <button class="ai-sum-badge" data-sum-index="${i}" title="${escapeHtml(i18n.t('summary.badge'))}">${escapeHtml(i18n.t('summary.badge'))}</button>
        <div class="history-actions">
          <button class="history-action-btn" data-action="remove" data-index="${i}" aria-label="移除"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/></svg></button>
        </div>
      </div>
      <div class="video-info">
        <h3 class="video-title">${escapeHtml(title)}</h3>
        <div class="video-meta">
          ${(v.view_count > 0) ? `<span class="video-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg> ${v.view_count.toLocaleString()}</span>` : ''}
          ${(v.like_count > 0) ? `<span class="video-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z"/></svg> ${v.like_count.toLocaleString()}</span>` : ''}
          ${formatPubDate(v.published_at) ? `<span class="video-meta-item" title="發布日期"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/></svg> ${formatPubDate(v.published_at)}</span>` : ''}
          <span class="video-meta-item" title="觀看進度"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/></svg> ${escapeHtml(formatTime(h.watched_at))} · ${Math.round(pct)}%</span>
        </div>
        <div class="video-up" data-channel-id="${v.channel_id}">
          <img class="video-up-avatar" src="${escapeHtml(avatar)}" alt="" ${THUMB_ATTRS} onerror="this.style.visibility='hidden'">
          <span class="video-up-name">${escapeHtml(v.channel_name)}</span>
        </div>
        ${pct > 0 ? `<div class="history-progress"><div class="history-progress-bar" style="width:${pct}%"></div></div>` : ''}
      </div>
    </article>
    `;
  }).join('');
  container.querySelectorAll('.video-card').forEach(card => {
    const h = state.history[parseInt(card.dataset.index)];
    const v = historyVideo(h);
    const ch = card.querySelector('.video-up');
    if (ch && ch.dataset.channelId) ch.addEventListener('click', (e) => {
      e.stopPropagation();
      openChannel(ch.dataset.channelId);
    });
    const badge = card.querySelector('.ai-sum-badge');
    if (badge) badge.addEventListener('click', (e) => {
      e.stopPropagation();
      openSummary(v);
    });
    card.addEventListener('click', () => playVideo(v));
    card.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); } });
  });
  container.querySelectorAll('[data-action="remove"]').forEach(btn => {
    btn.addEventListener('click', e => {
      e.stopPropagation();
      const idx = parseInt(btn.dataset.index);
      const item = state.history[idx];
      mygo.call('HistoryService.RemoveWatchHistory', item.video_id, item.page).then(() => {
        state.history.splice(idx, 1);
        renderHistory();
        showToast(i18n.t('toast.removed_history'), 'success');
      });
    });
  });
}

function renderKeywordHistory() {}

function formatTime(date) {
  const d = new Date(date);
  const now = new Date();
  const diff = now - d;
  if (diff < 60000) return '剛剛';
  if (diff < 3600000) return `${Math.floor(diff / 60000)} 分鐘前`;
  if (diff < 86400000) return `${Math.floor(diff / 3600000)} 小時前`;
  return d.toLocaleDateString();
}

// Subscriptions
function updateSubCounts() {
  const el = document.getElementById('subCounts');
  if (!el) return;
  const yt = (state.ytSubscriptions || []).length;
  const local = (state.subscriptions || []).length;
  el.textContent = `官方 ${yt} 個 · 本機 ${local} 個`;
}

async function loadSubscriptions() {
  try {
    state.subscriptions = await mygo.call('SubscriptionService.GetSubscriptions');
  } catch (e) {
    showToast('載入訂閱失敗: ' + e.message, 'error');
  }
  renderSubscriptions();
  updateTabCounts();
  updateSubCounts();
  loadYTSubscriptions();
}

async function loadYTSubscriptions() {
  try {
    const list = await mygo.call('SubscriptionService.GetOfficialSubscriptions');
    state.ytSubscriptions = Array.isArray(list) ? list : [];
    state.ytSubError = '';
  } catch (e) {
    state.ytSubscriptions = [];
    state.ytSubError = e.message || String(e);
  }
  renderYTSubscriptions();
  updateSubCounts();
  const statusEl = document.getElementById('oauthStatus');
  if (statusEl) {
    statusEl.textContent = state.ytSubError
      ? state.ytSubError
      : (state.ytSubscriptions.length ? `${state.ytSubscriptions.length} 個官方訂閱` : '尚未完成 OAuth 登入');
  }
}

function renderYTSubscriptions() {
  const container = document.getElementById('ytSubList');
  const empty = document.getElementById('ytSubEmpty');
  if (!container || !empty) return;
  const title = empty.querySelector('h3');
  const hint = empty.querySelector('p');
  const list = state.ytSubscriptions || [];
  if (state.ytSubError) {
    if (title) title.textContent = i18n.t('subscriptions.official_error');
    if (hint) hint.textContent = state.ytSubError;
  } else if (!list.length) {
    if (title) title.textContent = i18n.t('subscriptions.official_empty');
    if (hint) hint.textContent = i18n.t('subscriptions.official_hint');
  }
  if (state.ytSubError || !list.length) {
    container.innerHTML = '';
    empty.style.display = 'flex';
    return;
  }
  empty.style.display = 'none';
  container.innerHTML = list.map(s => `
    <div class="sub-card" data-channel-id="${s.channel_id}" tabindex="0" role="button" title="${escapeHtml(s.name)}">
      <img class="sub-avatar" src="${escapeHtml(s.avatar || '')}" alt="" ${THUMB_ATTRS} onerror="this.style.visibility='hidden'">
      <div class="sub-card-name">${escapeHtml(s.name)}</div>
    </div>
  `).join('');
  container.querySelectorAll('.sub-card').forEach(card => {
    card.addEventListener('click', () => openChannel(card.dataset.channelId, 1, 'subscriptions'));
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); }
    });
  });
}

function renderSubscriptions() {
  const container = document.getElementById('subList');
  const empty = document.getElementById('subEmpty');
  if (!state.subscriptions || state.subscriptions.length === 0) {
    container.innerHTML = '';
    empty.style.display = 'flex';
    return;
  }
  empty.style.display = 'none';
  container.innerHTML = state.subscriptions.map(s => `
    <div class="sub-card" data-channel-id="${s.channel_id}" tabindex="0" role="button" title="${escapeHtml(s.name)}">
      <div class="sub-card-actions">
        <button class="danger" data-action="remove" data-channel-id="${s.channel_id}" title="移除" aria-label="移除"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/></svg></button>
      </div>
      <img class="sub-avatar" src="${escapeHtml(s.avatar || '')}" alt="" ${THUMB_ATTRS} onerror="this.style.visibility='hidden'">
      <div class="sub-card-name">${escapeHtml(s.name)}</div>
      ${s.subscribers ? `<div class="sub-card-fans">${Number(s.subscribers).toLocaleString()} 訂閱</div>` : ''}
    </div>
  `).join('');
  container.querySelectorAll('.sub-card').forEach(card => {
    card.addEventListener('click', e => {
      if (e.target.closest('.sub-card-actions')) return;
      openChannel(card.dataset.channelId);
    });
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); }
    });
  });
  container.querySelectorAll('[data-action="remove"]').forEach(btn => {
    btn.addEventListener('click', e => {
      e.stopPropagation();
      const channelId = btn.dataset.channelId;
      if (confirm(i18n.t('dialog.confirm') + ' 移除此訂閱？')) {
        mygo.call('SubscriptionService.RemoveSubscription', channelId).then(() => {
          loadSubscriptions();
          showToast(i18n.t('toast.removed_subscription'), 'success');
        });
      }
    });
  });
}

// Settings
async function loadSettings() {
  try {
    state.config = await mygo.call('SettingsService.GetConfig');
    applySettingsToUI(state.config);
  } catch (e) {
    showToast('載入設定失敗: ' + e.message, 'error');
  }
}

function applySettingsToUI(cfg) {
  const isInternal = cfg.playback_mode === 'internal' || cfg.use_internal;
  // "shaka" is a legacy value for the native media mode; normalize to "native".
  document.getElementById('playbackMode').value =
    cfg.playback_mode === 'shaka' ? 'native' : (cfg.playback_mode || 'internal');
  document.getElementById('mpvPathRow').style.display = isInternal ? 'none' : 'flex';
  document.getElementById('playerArgsRow2').style.display = isInternal ? 'none' : 'flex';
  document.getElementById('hwdecRow').style.display = isInternal ? 'flex' : 'none';
  document.getElementById('voRendererRow').style.display = isInternal ? 'flex' : 'none';
  document.getElementById('hwdecSelect').value = cfg.hwdec || 'd3d11va-copy';
  document.getElementById('voRendererSelect').value = cfg.vo_renderer || 'gpu';
  document.getElementById('mpvPath').value = cfg.mpv_path || '';
  document.getElementById('playerArgs2').value = cfg.player_args || '';
  document.getElementById('themeSelect').value = cfg.theme || 'dark';
  document.getElementById('languageSelect').value = cfg.language || 'zh-TW';
  document.getElementById('oauthClientId').value = cfg.oauth_client_id || '';
  document.getElementById('oauthClientSecret').value = cfg.oauth_client_secret || '';
  document.getElementById('oauthRedirectUri').value = cfg.oauth_redirect_uri || 'http://localhost:8080/callback';
  document.getElementById('apiKey').value = cfg.api_key || '';
  document.getElementById('llmBaseUrl').value = cfg.llm_base_url || '';
  document.getElementById('llmApiKey').value = cfg.llm_api_key || '';
  document.getElementById('llmModel').value = cfg.llm_model || '';
  document.getElementById('llmThinking').value = cfg.llm_thinking || 'auto';
  const tempEl = document.getElementById('llmTemperature');
  if (tempEl) {
    const tv = (typeof cfg.llm_temperature === 'number') ? cfg.llm_temperature : 0.3;
    tempEl.value = tv;
    const tvLabel = document.getElementById('llmTemperatureValue');
    if (tvLabel) tvLabel.textContent = String(tv);
  }
  document.getElementById('summaryLang').value = cfg.summary_lang || 'zh-Hant';
  document.getElementById('summaryPrompt').value = cfg.summary_prompt || '';
  const ttsVoiceSel = document.getElementById('ttsVoice');
  if (ttsVoiceSel) ttsVoiceSel.value = cfg.tts_voice || 'auto';
  const ttsSpeedSel = document.getElementById('ttsSpeed');
  if (ttsSpeedSel) ttsSpeedSel.value = cfg.tts_speed || '1.15';
  const sapiVoiceSel = document.getElementById('sapiVoice');
  if (sapiVoiceSel) sapiVoiceSel.value = cfg.sapi_voice || 'auto';
  fillTTSVoices(cfg.summary_lang || 'zh-Hant', cfg.tts_voice || 'auto');
  const llmStatus = document.getElementById('llmStatus');
  if (llmStatus) {
    const ready = cfg.llm_base_url && cfg.llm_api_key && cfg.llm_model;
    llmStatus.textContent = ready ? i18n.t('settings.llm_ready') : i18n.t('settings.llm_missing');
    llmStatus.style.color = ready ? 'var(--success, #4caf50)' : 'var(--fg-muted)';
  }
  document.getElementById('preferQuality').value = cfg.prefer_quality || 1080;
  document.getElementById('preferCodec').value = cfg.prefer_codec || 'av01';
  document.getElementById('autoPlay').checked = cfg.auto_play !== false;
  document.getElementById('volumeSlider').value = cfg.volume || 100;
  document.getElementById('volumeValue').textContent = (cfg.volume || 100) + '%';
  document.getElementById('dualSubtitle').checked = cfg.dual_subtitle === true;
  document.getElementById('dualTargetLang').value = cfg.dual_target_lang || 'en';
  document.getElementById('defaultSubLang').value = cfg.default_sub_lang || '';
  
  // Microsoft Translator
  document.getElementById('msTranslatorKey').value = cfg.ms_translator_key || '';
  document.getElementById('msTranslatorEndpoint').value = cfg.ms_translator_endpoint || '';
  document.getElementById('msTranslatorRegion').value = cfg.ms_translator_region || '';
  
  // DeepL
  document.getElementById('deepLKey').value = cfg.deepl_key || '';
  document.getElementById('deepLEndpoint').value = cfg.deepl_endpoint || '';

  applyTheme(cfg.theme || 'dark');
  i18n.init(cfg.language || 'zh-TW');
}

function toggleExternalPlayerRows(useInternal) {
  document.getElementById('mpvPathRow').style.display = useInternal ? 'none' : 'flex';
  document.getElementById('playerArgsRow2').style.display = useInternal ? 'none' : 'flex';
  document.getElementById('hwdecRow').style.display = useInternal ? 'flex' : 'none';
  document.getElementById('voRendererRow').style.display = useInternal ? 'flex' : 'none';
}

function collectSettingsFromUI() {
  const mode = document.getElementById('playbackMode').value;
  const isInternal = mode === 'internal';
  const mpvPath = document.getElementById('mpvPath').value;
  const activePath = mode === 'mpv' ? mpvPath : '';
  return {
    use_internal: isInternal,
    playback_mode: mode,
    player_path: isInternal ? '' : activePath,
    mpv_path: mpvPath,
    player_args: isInternal ? '' : document.getElementById('playerArgs2').value,
    theme: document.getElementById('themeSelect').value,
    language: document.getElementById('languageSelect').value,
    oauth_client_id: (document.getElementById('oauthClientId').value || '').trim(),
    oauth_client_secret: (document.getElementById('oauthClientSecret').value || '').trim(),
    oauth_redirect_uri: (document.getElementById('oauthRedirectUri').value || '').trim() || 'http://localhost:8080/callback',
    api_key: (document.getElementById('apiKey').value || '').trim(),
    llm_base_url: (document.getElementById('llmBaseUrl').value || '').trim(),
    llm_api_key: (document.getElementById('llmApiKey').value || '').trim(),
    llm_model: (document.getElementById('llmModel').value || '').trim(),
    llm_thinking: document.getElementById('llmThinking').value || 'auto',
    llm_temperature: parseFloat(document.getElementById('llmTemperature').value),
    summary_lang: document.getElementById('summaryLang').value || 'zh-Hant',
    summary_prompt: (document.getElementById('summaryPrompt').value || '').trim(),
    tts_voice: document.getElementById('ttsVoice') ? document.getElementById('ttsVoice').value : 'auto',
    sapi_voice: document.getElementById('sapiVoice') ? document.getElementById('sapiVoice').value : 'auto',
    tts_speed: document.getElementById('ttsSpeed') ? document.getElementById('ttsSpeed').value : '1.15',
    prefer_quality: parseInt(document.getElementById('preferQuality').value),
    prefer_codec: document.getElementById('preferCodec').value,
    auto_play: document.getElementById('autoPlay').checked,
    volume: parseFloat(document.getElementById('volumeSlider').value),
    hwdec: document.getElementById('hwdecSelect').value,
    vo_renderer: document.getElementById('voRendererSelect').value,
    dual_subtitle: document.getElementById('dualSubtitle').checked,
    dual_target_lang: document.getElementById('dualTargetLang').value,
    default_sub_lang: document.getElementById('defaultSubLang').value,
    // Subtitle appearance (native player + mpv sub-* options).
    subtitle_style: {
      font: (document.getElementById('subStyleFont') || {}).value || '',
      size: parseInt((document.getElementById('subStyleSize') || {}).value || '0', 10) || 0,
      color: (document.getElementById('subStyleColor') || {}).value || '',
      bg: parseInt((document.getElementById('subStyleBg') || {}).value || '0', 10) || 0,
      pos: parseInt((document.getElementById('subStylePos') || {}).value || '0', 10) || 0,
    },
    // Microsoft Translator
    ms_translator_key: (document.getElementById('msTranslatorKey').value || '').trim(),
    ms_translator_endpoint: (document.getElementById('msTranslatorEndpoint').value || '').trim(),
    ms_translator_region: (document.getElementById('msTranslatorRegion').value || '').trim(),
    // DeepL
    deepl_key: (document.getElementById('deepLKey').value || '').trim(),
    deepl_endpoint: (document.getElementById('deepLEndpoint').value || '').trim()
  };
}

async function saveSettings() {
  const cfg = collectSettingsFromUI();
  try {
    await mygo.call('SettingsService.SaveConfig', cfg);
    state.config = cfg;
    applySettingsToUI(cfg);
    // Mirror the subtitle appearance to the key the native player reads, so
    // both the mpv players (via config) and the native player stay in sync.
    try {
      const prev = JSON.parse(localStorage.getItem('ytgo_sub_style') || 'null') || {};
      localStorage.setItem('ytgo_sub_style', JSON.stringify(Object.assign(prev, {
        font: cfg.subtitle_style.font || prev.font || 'Microsoft JhengHei',
        size: cfg.subtitle_style.size || 40,
        pos: cfg.subtitle_style.pos || 0,
        color: cfg.subtitle_style.color || '#ffffff',
        bg: cfg.subtitle_style.bg || 55,
      })));
    } catch (e2) {}
    showToast(i18n.t('toast.settings_saved'), 'success');
  } catch (e) {
    showToast('儲存失敗: ' + e.message, 'error');
  }
}

async function resetSettings() {
  if (confirm(i18n.t('dialog.confirm') + ' 重置所有設定？')) {
    try {
      await mygo.call('SettingsService.ResetConfig');
      await loadSettings();
      showToast('設定已重置', 'success');
    } catch (e) {
      showToast('重置失敗: ' + e.message, 'error');
    }
  }
}

async function validatePaths() {
  const cfg = collectSettingsFromUI();
  try {
    const result = await mygo.call('SettingsService.ValidateSettingsPaths', cfg);
    let html = '<div style="display:flex;flex-direction:column;gap:12px;">';
    for (const [key, val] of Object.entries(result)) {
      const icon = val.valid ? '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>' : '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/></svg>';
      html += `<div style="display:flex;align-items:center;gap:12px;padding:12px;background:var(--bg-tertiary);border-radius:8px;">${icon}<div><strong>${key === 'player' ? '播放器' : 'mpv'}</strong><br><small style="color:var(--fg-muted)">${val.message}</small></div></div>`;
    }
    html += '</div>';
    document.getElementById('validateContent').innerHTML = html;
    showModal('validateModal');
  } catch (e) {
    showToast('驗證失敗: ' + e.message, 'error');
  }
}

// Tabs
function switchTab(tab) {
  state.currentTab = tab;
  document.querySelectorAll('.tab').forEach(t => {
    t.classList.toggle('active', t.dataset.tab === tab);
    t.setAttribute('aria-selected', t.dataset.tab === tab);
  });
  document.querySelectorAll('.section').forEach(s => {
    s.classList.toggle('active', s.id === tab + 'Section');
  });
  if (tab === 'history') loadHistory();
  if (tab === 'subscriptions') loadSubscriptions();
  if (tab === 'settings') { loadSettings(); updateSubtitlesStatus(); }
  if (tab === 'summary' && !state.currentSummaryVideo) restoreLastSummary();
  if (tab !== 'summary' && state.summarySpeaking) stopSpeaking();
  saveSession();
}

function updateTabCounts() {
  document.getElementById('searchCount').textContent = state.videos.length;
  document.getElementById('historyCount').textContent = state.history.length;
  document.getElementById('subCount').textContent = state.subscriptions.length;
}

// Session persistence
function saveSession() {
  const s = {
    view: state.view === 'channel' ? 'channel' : 'search',
    tab: state.currentTab,
    keyword: state.lastKeyword || '',
    page: state.searchPage || 1,
    channel_id: state.channelId || '',
    channel_page: state.channelPage || 1,
    channel_origin: state.channelOrigin || 'search',
  };
  mygo.call('SessionService.SaveSession', s).catch(() => {});
}

function restoreCachedResults() {
  try {
    const raw = localStorage.getItem('ytgo_last_results');
    if (!raw) return false;
    const cached = JSON.parse(raw);
    if (!cached || !cached.keyword) return false;

    // Rebuild the in-memory cache so pages 2-6 are navigable without a re-search
    // (previously only page 1 was cached, so pages 2-6 were dead on reopen).
    const kw = cached.keyword;
    const cache = state.searchCache[kw] = {
      pages: (cached.pages && Object.keys(cached.pages).length) ? cached.pages : {},
      tokens: cached.tokens || {},
      total: cached.total || 0,
      loading: false,
    };
    // Old format stored only the current page as `videos`.
    if (!cache.pages[cached.page || 1] && Array.isArray(cached.videos) && cached.videos.length) {
      cache.pages[cached.page || 1] = cached.videos;
    }

    const totalPages = cached.total_pages || 1;
    const targetPage = Math.min(Math.max(1, cached.page || 1), 6);
    const pageResults = cache.pages[targetPage] || cache.pages[1] || [];
    if (pageResults.length === 0) return false;

    state.videos = pageResults;
    state.lastKeyword = kw;
    state.searchPage = targetPage;
    state.searchTotalPages = totalPages;
    renderVideoGrid('searchGrid', pageResults);
    renderSearchPager(targetPage, totalPages, cache.total || 0);
    updatePageIndicator(targetPage, totalPages, cache.total || 0);
    setSearchKeywordLabel(kw);
    updateTabCounts();
    updateSortBtnState();
    // Restore the exact scroll position of the search list (after layout).
    if (typeof cached.scroll === 'number' && cached.scroll > 0) {
      const sec = document.getElementById('searchSection');
      requestAnimationFrame(function () {
        requestAnimationFrame(function () { if (sec) sec.scrollTop = cached.scroll; });
      });
    }
    return true;
  } catch (e) {
    return false;
  }
}

// Subtitle appearance (font/size/position/color/background) for the native
// media player, pre-settable from the Settings page. Stored in the same
// localStorage key the native player reads ("ytgo_sub_style").
const SUB_STYLE_DEFAULTS = { font: 'Microsoft JhengHei', size: 40, pos: 0, color: '#ffffff', bg: 55 };
function readSubStyle() {
  try {
    const s = JSON.parse(localStorage.getItem('ytgo_sub_style') || 'null');
    return Object.assign({}, SUB_STYLE_DEFAULTS, s || {});
  } catch (e) { return Object.assign({}, SUB_STYLE_DEFAULTS); }
}
function writeSubStyle(patch) {
  const merged = Object.assign({}, readSubStyle(), patch);
  try { localStorage.setItem('ytgo_sub_style', JSON.stringify(merged)); } catch (e) {}
}
function initSubtitleStyleSettings() {
  const font = document.getElementById('subStyleFont');
  const size = document.getElementById('subStyleSize');
  const pos = document.getElementById('subStylePos');
  const color = document.getElementById('subStyleColor');
  const bg = document.getElementById('subStyleBg');
  if (!font || !size || !pos || !color || !bg) return;

  const cur0 = readSubStyle();
  // Prefer the saved config (which the mpv players read) over localStorage.
  const cs = state.config && state.config.subtitle_style;
  const cur = (cs && cs.font) ? Object.assign({}, cur0, cs) : cur0;
  size.value = cur.size; document.getElementById('subStyleSizeVal').textContent = cur.size + 'px';
  pos.value = cur.pos; document.getElementById('subStylePosVal').textContent = cur.pos + '%';
  color.value = /^#([0-9a-f]{6})$/i.test(cur.color) ? cur.color : '#ffffff';
  bg.value = cur.bg; document.getElementById('subStyleBgVal').textContent = cur.bg + '%';

  size.addEventListener('input', () => {
    document.getElementById('subStyleSizeVal').textContent = size.value + 'px';
    writeSubStyle({ size: parseInt(size.value, 10) });
  });
  pos.addEventListener('input', () => {
    document.getElementById('subStylePosVal').textContent = pos.value + '%';
    writeSubStyle({ pos: parseInt(pos.value, 10) });
  });
  color.addEventListener('input', () => writeSubStyle({ color: color.value }));
  bg.addEventListener('input', () => {
    document.getElementById('subStyleBgVal').textContent = bg.value + '%';
    writeSubStyle({ bg: parseInt(bg.value, 10) });
  });

  // Font list (localized names from DirectWrite); keep the current font even
  // if it's not in the list.
  mygo.call('PlayerService.GetSystemFonts').then(list => {
    if (!list || !list.length) list = ['Microsoft JhengHei'];
    const names = list.slice();
    if (cur.font && names.indexOf(cur.font) === -1) names.push(cur.font);
    font.innerHTML = names.map(n => `<option value="${n.replace(/"/g, '&quot;')}" style="font-family:${n};">${n}</option>`).join('');
    font.value = cur.font;
    font.addEventListener('change', () => writeSubStyle({ font: font.value }));
  }).catch(() => {
    font.innerHTML = `<option value="${cur.font}">${cur.font}</option>`;
    font.value = cur.font;
    font.addEventListener('change', () => writeSubStyle({ font: font.value }));
  });
}

async function restoreSession() {
  let s;
  try { s = await mygo.call('SessionService.GetSession'); } catch (e) { return; }
  if (!s || !s.view) return;
  if (s.view === 'channel' && s.channel_id) {
    state.view = 'channel';
    state.channelId = s.channel_id;
    state.channelOrigin = s.channel_origin || 'search';
    state.lastKeyword = s.keyword || state.lastKeyword;
    state.searchPage = s.page || state.searchPage;
    switchTab('search');
    restoreCachedResults();
    openChannel(s.channel_id, s.channel_page || 1, s.channel_origin || 'search');
  } else if (s.view === 'search' && s.keyword) {
    switchTab('search');
    // Fast path: show the previously rendered list from localStorage instead of
    // re-running the network search. This is what we hit when returning from
    // the dedicated native player page (CloseNativePage reloads index.html,
    // which re-boots and re-searched every time). Only fall back to a fresh
    // search when there's no usable cache, or the cached list is for a
    // different keyword than the session's.
    if (restoreCachedResults() && state.lastKeyword === s.keyword) return;
    doSearch(s.keyword, 1);
  } else if (s.tab === 'subscriptions') {
    switchTab('subscriptions');
  } else if (s.tab === 'history') {
    switchTab('history');
  }
}

// Player
const SPEED_STEPS = [0.5, 0.6, 0.8, 1, 1.25, 1.5, 1.75, 2];
let speedIdx = SPEED_STEPS.indexOf(1);

function playVideo(video) {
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
  const isExternal = mode !== 'internal' && mode !== 'shaka' && mode !== 'native';
  if (isExternal) {
    mygo.call('PlayerService.Play', videoId, 0, 0, video.page || 1)
      .then(() => {
        recordWatch(video);
        showToast('已啟動外部播放器（' + mode + '）', 'success');
      })
      .catch(e => showToast('外部播放器啟動失敗: ' + e.message, 'error'));
    return;
  }

  // Native media mode (option 1): hand the whole window over to the dedicated
  // native player page. The in-page mpv overlay / DOM video is NOT used.
  // "native" is current; "shaka" is a legacy config value (still honored).
  if (mode === 'shaka' || mode === 'native') {
    recordWatch(video);
    mygo.call('PlayerService.OpenNativePage', videoId)
      .catch(e => showToast('開啟原生播放頁面失敗: ' + e.message, 'error'));
    return;
  }

  // Always hide channel view when playing a video
  document.getElementById('upChannelView').style.display = 'none';

  document.getElementById('playerOverlay').classList.add('show');
  document.body.style.overflow = 'hidden';

  mygo.call('PlayerService.Play', videoId, 0, 0, video.page || 1)
    .then(() => {
      recordWatch(video);
      return mygo.call('PlayerService.GetCurrentSubtitle')
        .then(key => {
          state.player.currentSubtitle = key || null;
          state.player.subtitleOn = key !== null && key !== '';
          updateSubtitleToggleUI(state.player.subtitleOn);
        })
        .catch(() => {
          state.player.subtitleOn = false;
          updateSubtitleToggleUI(false);
        });
    })
    .catch(e => {
      showToast('播放失敗: ' + e.message, 'error');
      closePlayer();
    });

  startPlayerProgress();
  startControlsAutohide();
}

function recordWatch(video) {
  if (!video) return;
  const item = {
    video_id: video.video_id || video.videoId || '',
    title: cleanTitle(video.title || ''),
    cover: video.cover || '',
    channel_name: video.channel_name || '',
    channel_id: video.channel_id || '',
    progress: 0,
    duration: parseDurationSeconds(video.duration) || 0,
    page: video.page || 1,
    // Enrichment so history cards match the search-result card spec.
    view_count: video.view_count || video.view || 0,
    like_count: video.like_count || 0,
    published_at: video.published_at || '',
  };
  if (!item.video_id) return;
  mygo.call('HistoryService.AddWatchHistory', item).then(() => {
    updateTabCounts();
  }).catch(() => {});
}

function parseDurationSeconds(str) {
  if (!str) return 0;
  const parts = String(str).split(':').map(x => parseInt(x, 10) || 0);
  if (parts.length === 1) return parts[0];
  if (parts.length === 2) return parts[0] * 60 + parts[1];
  return parts[0] * 3600 + parts[1] * 60 + (parts[2] || 0);
}

function closePlayer() {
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
window.closePlayer = closePlayer;

let progressInterval = null;
function startPlayerProgress() {
  stopPlayerProgress();
  progressInterval = setInterval(async () => {
    try {
      const status = await mygo.call('PlayerService.GetStatus');
      updatePlayerUI(status);
    } catch (e) {}
  }, 500);
}

function stopPlayerProgress() {
  if (progressInterval) { clearInterval(progressInterval); progressInterval = null; }
}

function reportVideoArea() {
  const el = document.getElementById('playerVideo');
  if (!el) return;
  const r = el.getBoundingClientRect();
  const iw = window.innerWidth || 1;
  const ih = window.innerHeight || 1;
  mygo.call('PlayerService.EmbedVideoArea', r.left / iw, r.top / ih, r.width / iw, r.height / ih).catch(() => {});
}

window.addEventListener('resize', () => {
  if (state.player.isOpen) requestAnimationFrame(reportVideoArea);
});

let controlsIdleTimer = null;
function startControlsAutohide() {
  clearControlsAutohide();
  const ov = document.getElementById('playerOverlay');
  if (!ov) return;
  ov.classList.remove('controls-hidden');
  requestAnimationFrame(reportVideoArea);
  controlsIdleTimer = setTimeout(() => ov.classList.add('controls-hidden'), 6000);
}
function clearControlsAutohide() {
  if (controlsIdleTimer) { clearTimeout(controlsIdleTimer); controlsIdleTimer = null; }
}
function pokeControls() {
  const ov = document.getElementById('playerOverlay');
  if (!ov) return;
  if (ov.classList.contains('controls-hidden')) ov.classList.remove('controls-hidden');
  clearControlsAutohide();
  controlsIdleTimer = setTimeout(() => ov.classList.add('controls-hidden'), 6000);
}

function updatePlayerUI(status) {
  state.player.paused = status.pause;
  state.player.position = status.position || 0;
  state.player.duration = status.duration || 0;
  state.player.volume = status.volume || 100;
  state.player.audioDelay = status.audio_delay || 0;

  const playPauseBtn = document.getElementById('playerPlayPauseBtn');
  playPauseBtn.querySelector('.play-icon').style.display = status.pause ? 'block' : 'none';
  playPauseBtn.querySelector('.pause-icon').style.display = status.pause ? 'none' : 'block';

  const progress = state.player.duration > 0 ? (state.player.position / state.player.duration * 100) : 0;
  document.getElementById('playerProgressFill').style.width = progress + '%';
  document.getElementById('playerTimeDisplay').textContent = formatDuration(state.player.position) + ' / ' + formatDuration(state.player.duration);

  const muteBtn = document.getElementById('playerMuteBtn');
  muteBtn.querySelector('.volume-high').style.display = state.player.muted || state.player.volume === 0 ? 'none' : 'block';
  muteBtn.querySelector('.volume-low').style.display = (!state.player.muted && state.player.volume > 0 && state.player.volume < 50) ? 'block' : 'none';
  muteBtn.querySelector('.volume-muted').style.display = (state.player.muted || state.player.volume === 0) ? 'block' : 'none';
  document.getElementById('playerVolumeSlider').value = state.player.volume;

  syncAudioDelayUI(status.audio_delay || 0);
}

// Audio-delay (A/V sync) slider. Drag the slider OR use ←/→ keys to nudge
// the audio by 100ms steps, clamped to ±10s. Go echoes back nudges via
// window.applyAudioDelay; this mirrors that into the slider without clobbering
// a slider the user is actively dragging.
let audioDelayDragging = false;
function formatAudioDelay(sec) {
  sec = Math.round((Number(sec) || 0) * 10) / 10;
  const sign = sec > 0 ? '+' : (sec < 0 ? '-' : '');
  return 'A ' + sign + Math.abs(sec).toFixed(1) + 's';
}
function syncAudioDelayUI(sec) {
  const label = document.getElementById('audioDelayValue');
  const slider = document.getElementById('audioDelaySlider');
  if (label) label.textContent = formatAudioDelay(sec);
  if (slider && !audioDelayDragging) slider.value = sec;
}
window.applyAudioDelay = function (sec) { syncAudioDelayUI(sec); };

function formatDuration(sec) {
  if (!sec || sec < 0) return '00:00';
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${m.toString().padStart(2, '0')}:${s.toString().padStart(2, '0')}`;
}

// ── Updater ───────────────────────────────────────────────────────────────
// Startup silently checks GitHub Releases; if newer, only the badge next to
// the search box appears. The update dialog (shared by the badge and the
// About page's 檢查更新 button) is the only place that actually installs.
const updater = { info: null, polling: 0 };
let currentBuildID = '';
const ytdlp = { status: null, polling: 0 };

function fetchUpdateInfo() {
  return mygo.call('UpdateService.CheckForUpdate').then(info => {
    updater.info = (info && info.available && info.url) ? info : null;
    return updater.info;
  });
}

function formatBytes(n) {
  if (!n) return '';
  const mb = n / (1024 * 1024);
  return mb >= 1 ? mb.toFixed(1) + ' MB' : Math.round(n / 1024) + ' KB';
}

function showUpdateBadge(info) {
  const badge = document.getElementById('updateBadge');
  if (!badge) return;
  document.getElementById('updateBadgeText').textContent = `${i18n.t('update.badge')} v${info.version}`;
  badge.classList.add('show');
}

function openUpdateModal() {
  const info = updater.info;
  if (!info) return;
  document.getElementById('updateVersionText').textContent = `v${info.version}`;
  document.getElementById('updateSizeText').textContent =
    `${i18n.t('update.current')} ${currentBuildID || '?'} · ${formatBytes(info.size)}`;
  document.getElementById('updateInfo').style.display = '';
  document.getElementById('updateProgressWrap').style.display = 'none';
  document.getElementById('updateError').style.display = 'none';
  document.getElementById('updateProgressBar').style.width = '0%';
  document.getElementById('updateProgressText').textContent = '';
  const confirmBtn = document.getElementById('updateConfirmBtn');
  confirmBtn.disabled = false;
  confirmBtn.textContent = i18n.t('update.confirm');
  document.getElementById('updateCancelBtn').disabled = false;
  showModal('updateModal');
}

function resetUpdateDialog(errMsg) {
  if (updater.polling) { clearInterval(updater.polling); updater.polling = 0; }
  document.getElementById('updateInfo').style.display = '';
  document.getElementById('updateProgressWrap').style.display = 'none';
  const confirmBtn = document.getElementById('updateConfirmBtn');
  confirmBtn.disabled = false;
  confirmBtn.textContent = i18n.t('update.confirm');
  document.getElementById('updateCancelBtn').disabled = false;
  const errEl = document.getElementById('updateError');
  if (errMsg) {
    errEl.textContent = `${i18n.t('update.failed')}: ${errMsg}`;
    errEl.style.display = '';
  } else {
    errEl.style.display = 'none';
  }
}

// Download the installer while polling progress; the backend spawns the
// hidden install helper and exits the app once the download completes.
function startUpdate() {
  const confirmBtn = document.getElementById('updateConfirmBtn');
  confirmBtn.disabled = true;
  document.getElementById('updateCancelBtn').disabled = true;
  confirmBtn.textContent = i18n.t('update.downloading');
  document.getElementById('updateInfo').style.display = 'none';
  document.getElementById('updateProgressWrap').style.display = '';
  document.getElementById('updateError').style.display = 'none';

  mygo.call('UpdateService.DownloadAndInstall').catch(err => {
    resetUpdateDialog(err);
  });

  if (updater.polling) clearInterval(updater.polling);
  updater.polling = setInterval(() => {
    mygo.call('UpdateService.GetProgress').then(p => {
      const pct = Math.max(0, Math.min(100, Math.round(p.percent || 0)));
      document.getElementById('updateProgressBar').style.width = pct + '%';
      document.getElementById('updateProgressText').textContent =
        `${i18n.t('update.downloading')} ${pct}%`;
      if (p.error) {
        resetUpdateDialog(p.error);
      } else if (p.done) {
        if (updater.polling) { clearInterval(updater.polling); updater.polling = 0; }
        document.getElementById('updateProgressText').textContent = i18n.t('update.installing');
        document.getElementById('updateCancelBtn').disabled = true;
      }
    }).catch(() => {});
  }, 400);
}

function checkUpdatesFromSettings() {
  fetchUpdateInfo().then(info => {
    if (info) openUpdateModal();
    else showToast(i18n.t('update.uptodate'), 'success');
  }).catch(err => showToast(`${i18n.t('update.failed')}: ${err}`, 'error'));
}

// Silent startup check: badge only, no dialog, no error toasts.
function runStartupUpdateCheck() {
  fetchUpdateInfo().then(info => {
    if (info) showUpdateBadge(info);
  }).catch(() => {});
}

// ---- yt-dlp detection / download ----

async function fetchYtdlpStatus() {
  try {
    const s = await mygo.call('SettingsService.GetYtdlpStatus');
    ytdlp.status = s;
    renderYtdlpStatus(s);
    return s;
  } catch (e) {
    console.log('[yt-dlp] status fetch failed:', e);
    return null;
  }
}

function renderYtdlpStatus(s) {
  const desc = document.getElementById('ytdlpStatusDesc');
  const btn = document.getElementById('ytdlpDownloadBtn');
  const progressWrap = document.getElementById('ytdlpProgressWrap');
  const bar = document.getElementById('ytdlpProgressBar');
  const pctText = document.getElementById('ytdlpProgressText');
  const errEl = document.getElementById('ytdlpError');
  if (!desc || !btn) return;

  if (s.available) {
    desc.textContent = `${i18n.t('ytdlp.status_available')} · ${i18n.t('ytdlp.version', { version: s.version || '?' })}`;
    btn.style.display = 'none';
    progressWrap.style.display = 'none';
    errEl.style.display = 'none';
    desc.style.color = '';
  } else {
    desc.textContent = i18n.t('ytdlp.status_missing');
    desc.style.color = 'var(--error)';
    btn.style.display = '';
    btn.disabled = false;
    btn.textContent = i18n.t('ytdlp.download_btn');
    progressWrap.style.display = 'none';
    errEl.style.display = 'none';
    if (bar) { bar.style.width = '0%'; }
    if (pctText) pctText.textContent = '0%';
  }
}

function resetYtdlpDialog(errMsg) {
  if (ytdlp.polling) { clearInterval(ytdlp.polling); ytdlp.polling = 0; }
  const btn = document.getElementById('ytdlpModalInstallBtn');
  const skipBtn = document.getElementById('ytdlpModalSkipBtn');
  if (btn) { btn.disabled = false; btn.textContent = i18n.t('ytdlp.install_btn'); }
  if (skipBtn) skipBtn.disabled = false;
  const errEl = document.getElementById('ytdlpModalError');
  if (errMsg) { errEl.textContent = `${i18n.t('ytdlp.download_failed', { error: errMsg })}`; errEl.style.display = ''; }
  else { errEl.style.display = 'none'; }
  const bar = document.getElementById('ytdlpModalProgressBar');
  const pct = document.getElementById('ytdlpModalProgressText');
  if (bar) bar.style.width = '0%';
  if (pct) pct.textContent = '0%';
}

function openYtdlpModal(text) {
  const tEl = document.getElementById('ytdlpModalText');
  if (tEl) tEl.textContent = text || i18n.t('ytdlp.install_prompt');
  const progWrap = document.getElementById('ytdlpModalProgressWrap');
  if (progWrap) progWrap.style.display = 'none';
  const errEl = document.getElementById('ytdlpModalError');
  if (errEl) errEl.style.display = 'none';
  const bar = document.getElementById('ytdlpModalProgressBar');
  const pct = document.getElementById('ytdlpModalProgressText');
  if (bar) bar.style.width = '0%';
  if (pct) pct.textContent = '0%';
  showModal('ytdlpModal');
}

function startYtdlpDownload() {
  const btn = document.getElementById('ytdlpModalInstallBtn');
  const skipBtn = document.getElementById('ytdlpModalSkipBtn');
  const progWrap = document.getElementById('ytdlpModalProgressWrap');
  const bar = document.getElementById('ytdlpModalProgressBar');
  const pct = document.getElementById('ytdlpModalProgressText');
  const errEl = document.getElementById('ytdlpModalError');

  if (btn) { btn.disabled = true; btn.textContent = i18n.t('ytdlp.downloading', { percent: 0 }); }
  if (skipBtn) skipBtn.disabled = true;
  if (errEl) errEl.style.display = 'none';
  if (progWrap) progWrap.style.display = '';
  if (bar) bar.style.width = '0%';
  if (pct) pct.textContent = '0%';

  mygo.call('SettingsService.DownloadYtdlp').then(r => {
    if (ytdlp.polling) { clearInterval(ytdlp.polling); ytdlp.polling = 0; }
    if (btn) { btn.textContent = i18n.t('ytdlp.download_done'); btn.disabled = false; }
    if (skipBtn) skipBtn.disabled = false;
    if (progWrap) progWrap.style.display = 'none';
    fetchYtdlpStatus();
    showToast(i18n.t('ytdlp.download_done'), 'success');
  }).catch(err => {
    resetYtdlpDialog(err.message || String(err));
  });

  if (ytdlp.polling) clearInterval(ytdlp.polling);
  ytdlp.polling = setInterval(() => {
    mygo.call('SettingsService.GetYtdlpDownloadProgress').then(p => {
      const pc = Math.max(0, Math.min(100, Math.round(p.percent || 0)));
      if (bar) bar.style.width = pc + '%';
      if (pct) pct.textContent = i18n.t('ytdlp.downloading', { percent: pc });
      if (btn) btn.textContent = i18n.t('ytdlp.downloading', { percent: pc });
      if (p.error) { resetYtdlpDialog(p.error); }
      else if (p.done) {
        if (ytdlp.polling) { clearInterval(ytdlp.polling); ytdlp.polling = 0; }
        if (btn) { btn.textContent = i18n.t('ytdlp.download_done'); btn.disabled = false; }
        if (skipBtn) skipBtn.disabled = false;
      }
    }).catch(() => {});
  }, 400);
}

// Settings page yt-dlp download button
function bindYtdlpSettings() {
  const btn = document.getElementById('ytdlpDownloadBtn');
  const progWrap = document.getElementById('ytdlpProgressWrap');
  const bar = document.getElementById('ytdlpProgressBar');
  const pct = document.getElementById('ytdlpProgressText');
  const errEl = document.getElementById('ytdlpError');
  if (!btn) return;
  btn.addEventListener('click', () => {
    if (ytdlp.status && ytdlp.status.available) return;
    btn.disabled = true;
    if (progWrap) progWrap.style.display = '';
    if (bar) bar.style.width = '0%';
    if (pct) pct.textContent = '0%';
    if (errEl) errEl.style.display = 'none';
    mygo.call('SettingsService.DownloadYtdlp').then(r => {
      if (ytdlp.polling) { clearInterval(ytdlp.polling); ytdlp.polling = 0; }
      btn.disabled = false;
      if (progWrap) progWrap.style.display = 'none';
      fetchYtdlpStatus();
      showToast(i18n.t('ytdlp.download_done'), 'success');
    }).catch(err => {
      btn.disabled = false;
      if (errEl) { errEl.textContent = `${i18n.t('ytdlp.download_failed', { error: err.message || String(err) })}`; errEl.style.display = ''; }
    });
    if (ytdlp.polling) clearInterval(ytdlp.polling);
    ytdlp.polling = setInterval(() => {
      mygo.call('SettingsService.GetYtdlpDownloadProgress').then(p => {
        const pc = Math.max(0, Math.min(100, Math.round(p.percent || 0)));
        if (bar) bar.style.width = pc + '%';
        if (pct) pct.textContent = i18n.t('ytdlp.downloading', { percent: pc });
        if (p.error) { btn.disabled = false; if (errEl) { errEl.textContent = p.error; errEl.style.display = ''; } }
        else if (p.done) {
          if (ytdlp.polling) { clearInterval(ytdlp.polling); ytdlp.polling = 0; }
          btn.disabled = false;
        }
      }).catch(() => {});
    }, 400);
  });
}

// i18n helper: replace {key} placeholders
function tpl(key, vars) {
  return i18n.t(key, vars);
}

// ---- startup: check yt-dlp, prompt install if missing ----

function runStartupYtdlpCheck() {
  return fetchYtdlpStatus().then(s => {
    if (!s || s.available) return;
    const text = tpl('ytdlp.install_prompt');
    openYtdlpModal(text);
  }).catch(() => {});
}

// Poll yt-dlp latest version and prompt update if local is stale
function runYtdlpUpdateCheck() {
  const status = ytdlp.status;
  if (!status || !status.available) return;
  const local = String(status.version || '');
  if (!/^\d+(\.\d+)*$/.test(local)) return;
  fetch("https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest", {
    headers: { "User-Agent": "YTGo" }
  }).then(r => r.json()).then(rel => {
    const tag = rel && rel.tag_name ? String(rel.tag_name).replace(/^v/, '') : null;
    if (!tag || !/^\d+(\.\d+)*$/.test(tag)) return;
    const localParts = local.split('.').map(Number);
    const tagParts = tag.split('.').map(Number);
    let older = false;
    for (let i = 0; i < Math.max(localParts.length, tagParts.length); i++) {
      const a = localParts[i] || 0;
      const b = tagParts[i] || 0;
      if (a < b) { older = true; break; }
      if (a > b) break;
    }
    if (older) {
      openYtdlpModal(tpl('ytdlp.update_prompt', { version: tag }));
    }
  }).catch(() => {});
}

// Event listeners
document.addEventListener('DOMContentLoaded', async () => {
  console.log('=== YTGo JS START ===');
  await mygo.call('ThemeService.GetThemeCSS', 'dark').then(css => {
    console.log('Theme CSS loaded');
    document.getElementById('theme-style').textContent = css;
  });

  console.log('Loading config...');
  const cfg = await mygo.call('SettingsService.GetConfig');
  console.log('Config loaded:', cfg);
  state.config = cfg;
  applySettingsToUI(cfg);
  await i18n.init(cfg.language || 'zh-TW');
  console.log('i18n initialized');

  restoreSession();

  // Populate the native-player subtitle appearance fields (font/size/pos/color/
  // background) from localStorage so the Settings page can pre-set them.
  initSubtitleStyleSettings();

  // Restore the last AI summary so the 總結 tab is never a blank slate.
  restoreLastSummary();

  mygo.call('SearchService.BuildID').then(id => {
    currentBuildID = id;
    const aboutVer = document.getElementById('aboutVersion');
    if (aboutVer) aboutVer.textContent = `Build ID: ${id}`;
    console.log('YTGo build:', id);
    showToast(`YTGo ${id} 已啟動`, 'info');
  }).catch(() => {});

  // Silently look for a newer release; only the badge next to the search box
  // shows up — nothing happens until the user clicks it.
  runStartupUpdateCheck();

  bindEvent('updateBadge', 'click', openUpdateModal);
  bindEvent('updateCancelBtn', 'click', () => hideModal('updateModal'));
  bindEvent('updateClose', 'click', () => hideModal('updateModal'));
  bindEvent('updateConfirmBtn', 'click', startUpdate);
  bindEvent('checkUpdateBtn', 'click', checkUpdatesFromSettings);

  bindYtdlpSettings();
  bindEvent('ytdlpModalClose', 'click', () => hideModal('ytdlpModal'));
  bindEvent('ytdlpModalSkipBtn', 'click', () => hideModal('ytdlpModal'));
  bindEvent('ytdlpModalInstallBtn', 'click', startYtdlpDownload);
  document.getElementById('ytdlpDownloadBtn')?.addEventListener('click', () => { /* handled in bindYtdlpSettings */ });

  // Check yt-dlp availability at startup; prompt install/update only after status is known.
  runStartupYtdlpCheck().then(() => runYtdlpUpdateCheck());

  console.log('DEBUG: Script executing, about to check DOM');
  setTimeout(() => {
    console.log('DEBUG: Search input element:', document.getElementById('searchInput'));
    console.log('DEBUG: Search button element:', document.getElementById('searchBtn'));
    console.log('DEBUG: All tabs:', document.querySelectorAll('.tab'));
    console.log('DEBUG: All sections:', document.querySelectorAll('.section'));
  }, 100);

  // Search
  const searchInput = document.getElementById('searchInput');
  const searchBtn = document.getElementById('searchBtn');

  function handleSearch() {
    const kw = searchInput.value.trim();
    if (kw) doSearch(kw, 1);
  }

  searchBtn.addEventListener('click', handleSearch);
  searchInput.addEventListener('keydown', e => { if (e.key === 'Enter') handleSearch(); });

  // Tabs
  document.querySelectorAll('.tab').forEach(tab => {
    tab.addEventListener('click', () => switchTab(tab.dataset.tab));
  });

  // Theme
  document.getElementById('themeBtn').addEventListener('click', toggleTheme);

  // Settings
  bindEvent('settingsBtn', 'click', () => switchTab('settings'));
  // 重置 / 儲存按鈕放在每個設定分類右上角，點擊行為仍為全域（收集所有欄位後存取）。
  document.querySelectorAll('[data-save-section]').forEach(b => {
    b.addEventListener('click', saveSettings);
  });
  document.querySelectorAll('[data-reset-section]').forEach(b => {
    b.addEventListener('click', resetSettings);
  });

  // Settings two-pane layout: left nav switches which panel is shown.
  const settingsNav = document.querySelector('.settings-nav');
  function showSettingsPanel(name) {
    const items = settingsNav ? settingsNav.querySelectorAll('.settings-nav-item') : [];
    const panels = document.querySelectorAll('.settings-section[data-panel]');
    items.forEach(it => {
      const on = it.dataset.panel === name;
      it.classList.toggle('active', on);
      it.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    panels.forEach(p => p.classList.toggle('active', p.dataset.panel === name));
    try { localStorage.setItem('ytgo_settings_panel', name); } catch (e) {}
  }
  if (settingsNav) {
    settingsNav.querySelectorAll('.settings-nav-item').forEach(it => {
      it.addEventListener('click', () => showSettingsPanel(it.dataset.panel));
    });
    let initial = 'player';
    try { initial = localStorage.getItem('ytgo_settings_panel') || 'player'; } catch (e) {}
    const hasInitial = Array.from(settingsNav.querySelectorAll('.settings-nav-item'))
      .some(it => it.dataset.panel === initial);
    if (!hasInitial) initial = 'player';
    showSettingsPanel(initial);
  }


  bindEvent('validatePathsBtn', 'click', validatePaths);
  bindEvent('testMsTranslatorBtn', 'click', async () => {
    const key = document.getElementById('msTranslatorKey').value.trim();
    const endpoint = document.getElementById('msTranslatorEndpoint').value.trim();
    const region = document.getElementById('msTranslatorRegion').value.trim();
    const statusEl = document.getElementById('msTranslatorTestStatus');
    if (!key || !endpoint || !region) {
      statusEl.textContent = '請先填寫 Key、端點、區域';
      statusEl.style.color = 'var(--error)';
      return;
    }
    const btn = document.getElementById('testMsTranslatorBtn');
    btn.disabled = true;
    statusEl.textContent = '測試中...';
    statusEl.style.color = 'var(--fg-muted)';
    try {
      await mygo.call('SettingsService.TestMSTranslator', key, endpoint, region);
      statusEl.textContent = '✓ 連線成功，可正常翻譯';
      statusEl.style.color = 'var(--success)';
    } catch (e) {
      statusEl.textContent = '✗ 失敗: ' + (e.message || String(e));
      statusEl.style.color = 'var(--error)';
    } finally {
      btn.disabled = false;
    }
  });
  bindEvent('testDeepLBtn', 'click', async () => {
    const key = document.getElementById('deepLKey').value.trim();
    const endpoint = document.getElementById('deepLEndpoint').value.trim() || 'https://api-free.deepl.com/v2/translate';
    const statusEl = document.getElementById('deepLTestStatus');
    if (!key) {
      statusEl.textContent = '請先填寫 API Key';
      statusEl.style.color = 'var(--error)';
      return;
    }
    const btn = document.getElementById('testDeepLBtn');
    btn.disabled = true;
    statusEl.textContent = '測試中...';
    statusEl.style.color = 'var(--fg-muted)';
    try {
      await mygo.call('SettingsService.TestDeepL', key, endpoint);
      statusEl.textContent = '✓ 連線成功，可正常翻譯';
      statusEl.style.color = 'var(--success)';
    } catch (e) {
      statusEl.textContent = '✗ 失敗: ' + (e.message || String(e));
      statusEl.style.color = 'var(--error)';
    } finally {
      btn.disabled = false;
    }
  });
  bindEvent('playbackMode', 'change', e => {
    toggleExternalPlayerRows(e.target.value === 'internal');
  });
  bindEvent('summaryLang', 'change', e => {
    fillTTSVoices(e.target.value, document.getElementById('ttsVoice') ? document.getElementById('ttsVoice').value : 'auto');
  });
  bindEvent('summaryBackBtn', 'click', () => switchTab(state.summaryBackTab || 'search'));
  bindEvent('summaryClearBtn', 'click', doClear);
  bindEvent('summaryRegenBtn', 'click', doRegen);
  bindEvent('summarySpeakBtn', 'click', speakSummary);
  bindEvent('summarySysSpeakBtn', 'click', speakWithSystem);
  // One button stops every voice source: Edge TTS segments, Web Speech
  // API, and the SAPI "Online (Natural)" engine.
  bindEvent('summaryStopAllBtn', 'click', () => {
    stopSpeaking(); // stops summaryAudio + sysSpeak + SAPI
    stopSapi();     // hard SAPI flush (safety, SapiStop is called again)
    showToast(i18n.t('summary.stop_all') + ' ✓', 'success');
  });
  bindEvent('summaryPauseBtn', 'click', () => {
    if (!summaryAudio) return;
    if (summaryAudio.paused) {
      summaryAudio.play();
      ttsPaused = false;
    } else {
      summaryAudio.pause();
      ttsPaused = true;
    }
    const label = document.querySelector('#summaryPauseBtn span[data-i18n]');
    if (label) label.textContent = ttsPaused ? i18n.t('summary.resume') : i18n.t('summary.pause');
  });
  const seekEl = document.getElementById('ttsSeek');
  if (seekEl) {
    seekEl.addEventListener('input', () => { ttsSeeking = true; });
    seekEl.addEventListener('change', () => {
      ttsSeeking = false;
      if (!summaryAudio || !ttsSegs.length) return;
      let target = parseFloat(seekEl.value) || 0;
      let idx = 0, acc = 0;
      for (let i = 0; i < ttsSegs.length; i++) {
        const d = ttsSegs[i].dur || 0;
        if (target < acc + d || i === ttsSegs.length - 1) { idx = i; break; }
        acc += d;
      }
      const within = target - acc;
      summaryAudio.currentTime = Math.max(0, Math.min(within, (ttsSegs[idx].dur || 1)));
      ttsIndex = idx;
      if (!summaryAudio.paused) summaryAudio.play().catch(() => {});
      updateTimeline();
    });
  }
  bindEvent('llmListModelsBtn', 'click', async () => {
    const base = (document.getElementById('llmBaseUrl').value || '').trim();
    const key = (document.getElementById('llmApiKey').value || '').trim();
    if (!base) { showToast('請先填寫 API Base URL', 'error'); return; }
    const btn = document.getElementById('llmListModelsBtn');
    btn.disabled = true;
    try {
      const models = await mygo.call('SummaryService.ListModels', base, key);
      const dl = document.getElementById('llmModels');
      if (dl) dl.innerHTML = (Array.isArray(models) ? models : []).map(m =>
        `<option value="${escapeHtml(m)}"></option>`).join('');
      showToast(`已列出 ${Array.isArray(models) ? models.length : 0} 個模型`, 'success');
    } catch (e) {
      showToast('探測失敗: ' + (e.message || String(e)), 'error', 8000);
    } finally {
      btn.disabled = false;
    }
  });

  // SAPI voice-engine status: show whether the Yunyang neural voice is
  // available, and fill the curated neural-voice picker (one male + one
  // female per language; all other SAPI tokens stay hidden).
  async function refreshSapiStatus() {
    const status = document.getElementById('sapiStatus');
    const warn = document.getElementById('sapiWarn');
    const sel = document.getElementById('sapiVoice');
    if (!status || !warn) return;
    let found = false;
    let voices = [];
    try {
      found = await mygo.call('TTSService.SapiHasYunyang');
      voices = await mygo.call('TTSService.SapiVoices');
      if (!Array.isArray(voices)) voices = [];
    } catch (e) {
      console.warn('SAPI 偵測失敗：', e);
    }
    if (found) {
      status.className = 'ok';
      status.textContent = i18n.t('settings.sapi_yes');
      warn.style.display = 'none';
    } else {
      status.className = 'warn';
      status.textContent = i18n.t('settings.sapi_no');
      warn.style.display = 'block';
    }
    if (sel) {
      // Keep the currently selected option; mark unavailable voices.
      const cur = sel.value;
      sel.innerHTML = '<option value="auto" data-i18n="settings.sapi_voice_auto">自動（雲揚）</option>' +
        voices.map(v =>
          `<option value="${v.id}" ${!v.found ? 'disabled' : ''}>${escapeHtml(v.label)}${v.found ? '' : '（未安裝）'}</option>`
        ).join('');
      sel.value = cur && [...sel.options].some(o => o.value === cur && !o.disabled) ? cur : 'auto';
    }
  }
  refreshSapiStatus();
  bindEvent('sapiRescanBtn', 'click', refreshSapiStatus);

  const browseMpvBtn = document.getElementById('browseMpvBtn');
  if (browseMpvBtn) {
    browseMpvBtn.addEventListener('click', async () => {
      try {
        console.log('[browseMpv] opening dialog...');
        const path = await mygo.call('SettingsService.BrowseFile', '選擇 mpv.exe');
        console.log('[browseMpv] result:', path ? path : '(cancelled/empty)');
        if (path) {
          const el = document.getElementById('mpvPath');
          if (el) el.value = path;
        }
      } catch (e) {
        console.error('[browseMpv] dialog error:', e);
        showToast('無法開啟檔案瀏覽對話框，請直接輸入 mpv.exe 路徑。原因: ' + (e.message || e), 'error', 12000);
      }
    });
  }

  // Login/Account
  bindEvent('loginBtn', 'click', () => switchTab('settings'));
  bindEvent('oauthLoginBtn', 'click', async () => {
    const btn = document.getElementById('oauthLoginBtn');
    const statusEl = document.getElementById('oauthStatus');
    const finish = () => { if (btn) btn.disabled = false; };
    try {
      if (btn) btn.disabled = true;
      if (statusEl) statusEl.textContent = '正在啟動 OAuth 登入…';
      const url = await mygo.call('LoginService.StartOAuthLogin');
      window.open(url, '_blank', 'width=520,height=680');
      if (statusEl) statusEl.textContent = '請在彈出的瀏覽器完成 Google 授權，完成後返回 YTGo…';
      showToast('請在瀏覽器完成 Google 授權', 'info');

      const manualBtn = document.getElementById('oauthManualBtn');
      const manualBox = document.getElementById('oauthManualBox');
      const manualCode = document.getElementById('oauthManualCode');
      const manualConfirm = document.getElementById('oauthManualConfirmBtn');

      const deadline = Date.now() + 5 * 60 * 1000;
      const poll = async () => {
        try {
          const res = await mygo.call('LoginService.GetOAuthLoginStatus');
          if (res && res.status === 'success') {
            if (statusEl) statusEl.textContent = res.message || '登入成功';
            showToast('OAuth 登入成功，官方訂閱已匯入', 'success');
            finish();
            await loadSettings();
            await loadYTSubscriptions();
            return;
          }
          if (res && res.status === 'error') {
            // 本機回調失敗（例如 WebView2 攜 localhost:8080 顯示 404），
            // 顯示手動輸入 Code 的後備方案。
            if (manualBtn) manualBtn.style.display = 'inline-block';
            if (statusEl) statusEl.textContent = '本機回調失敗，請點「手動輸入 Code」以授權連結完成登入：';
            showToast('本機回調失敗，可改用手動輸入 Code 登入', 'warning');
            finish();
            return;
          }
        } catch (e) {}
        if (Date.now() > deadline) {
          if (statusEl) statusEl.textContent = 'OAuth 登入逾時，請重試';
          finish();
          return;
        }
        setTimeout(poll, 1000);
      };
      setTimeout(poll, 1000);

      if (manualBtn) manualBtn.onclick = () => {
        if (manualBox) manualBox.style.display = 'block';
        if (statusEl) statusEl.textContent = '請將授權連結貼到 Chrome/Edge 完成 Google 授權，然後把 code= 後面的字串貼下來：';
      };
      if (manualConfirm) manualConfirm.onclick = async () => {
        const code = manualCode ? manualCode.value.trim() : '';
        if (!code) { showToast('請先貼入授權 Code', 'error'); return; }
        if (statusEl) statusEl.textContent = '正在以授權 Code 登入…';
        try {
          const res = await mygo.call('LoginService.CompleteOAuthManual', code);
          if (statusEl) statusEl.textContent = res.message || 'OAuth 登入成功';
          showToast('OAuth 登入成功，官方訂閱已匯入', 'success');
          finish();
          await loadSettings();
          await loadYTSubscriptions();
        } catch (e) {
          if (statusEl) statusEl.textContent = 'OAuth 登入失敗: ' + (e.message || String(e));
          showToast('OAuth 登入失敗: ' + (e.message || String(e)), 'error');
        }
      };
    } catch (e) {
      finish();
      if (statusEl) statusEl.textContent = e.message || String(e);
      showToast('OAuth 登入失敗: ' + e.message, 'error');
    }
  });
  bindEvent('importCookiesBtn', 'click', async () => {
    try {
      const filePath = await mygo.call('SettingsService.BrowseFile', '選擇 cookies.txt');
      if (!filePath) return;
      const cookies = await mygo.call('SettingsService.ImportCookies', filePath);
      showToast(`已匯入 ${Object.keys(cookies).length} 個 Cookie`, 'success');
      await loadSettings();
      loadYTSubscriptions();
    } catch (e) {
      showToast('匯入失敗: ' + e.message, 'error');
    }
  });
  bindEvent('verifyCookiesBtn', 'click', async () => {
    const btn = document.getElementById('verifyCookiesBtn');
    const statusEl = document.getElementById('cookiesStatus');
    btn.disabled = true;
    statusEl.textContent = '驗證中...';
    statusEl.style.color = 'var(--fg-muted)';
    try {
      const result = await mygo.call('SettingsService.ValidateCookies');
      if (result.valid) {
        statusEl.textContent = '✓ ' + result.message;
        statusEl.style.color = 'var(--success)';
        showToast('Cookie 有效', 'success');
      } else {
        statusEl.textContent = '✗ ' + result.message;
        statusEl.style.color = 'var(--error)';
        showToast(result.message, 'error');
      }
    } catch (e) {
      statusEl.textContent = '✗ 驗證失敗: ' + e.message;
      statusEl.style.color = 'var(--error)';
      showToast('驗證失敗: ' + e.message, 'error');
    } finally {
      btn.disabled = false;
    }
  });
  bindEvent('clearSubtitlesBtn', 'click', async () => {
    if (!confirm('確定要清除所有已下載的字幕檔嗎？')) return;
    try {
      const res = await mygo.call('SettingsService.ClearSubtitles');
      await updateSubtitlesStatus();
      showToast(`已清除 ${res.count} 個字幕檔（${res.size_mb} MB）`, 'success');
    } catch (e) {
      showToast('清除字幕失敗: ' + e.message, 'error');
    }
  });
  bindEvent('logoutBtn', 'click', async () => {
    if (confirm(i18n.t('dialog.confirm') + ' 登出？')) {
      await mygo.call('LoginService.ClearAuth');
      showToast('已登出', 'success');
      await loadSettings();
      loadYTSubscriptions();
    }
  });
  bindEvent('verifyAccountBtn', 'click', async () => {
    try {
      const status = await mygo.call('LoginService.GetAccountStatus');
      let msg = '';
      if (status.has_api_key) msg += 'API Key: 有效\n';
      if (status.has_oauth) msg += `OAuth: ${status.oauth_valid ? '有效' : '已過期'}\n`;
      if (status.has_cookies) msg += 'Cookies: 已設定\n';
      if (!msg) msg = '未設定任何認證';
      showToast(msg, 'info');
    } catch (e) {
      showToast('驗證失敗: ' + e.message, 'error');
    }
  });

  // Subscriptions
  bindEvent('addSubBtn', 'click', () => showModal('addSubModal'));
  bindEvent('addSubClose', 'click', () => hideModal('addSubModal'));
  bindEvent('addSubCancel', 'click', () => hideModal('addSubModal'));
  bindEvent('addSubConfirm', 'click', async () => {
    const input = document.getElementById('addSubInput');
    if (!input) return;
    const val = input.value.trim();
    if (!val) return;
    hideModal('addSubModal');
    try {
      await mygo.call('SubscriptionService.AddSubscription', val);
      showToast(i18n.t('toast.added_subscription'), 'success');
      loadSubscriptions();
    } catch (e) {
      showToast('新增訂閱失敗: ' + e.message, 'error');
    }
  });
  bindEvent('syncAllSubBtn', 'click', async () => {
    try {
      const result = await mygo.call('SubscriptionService.SyncAllSubscriptions');
      let total = 0;
      for (const v of Object.values(result || {})) total += v.length;
      showToast(`同步完成，發現 ${total} 個新影片`, 'success');
      loadSubscriptions();
    } catch (e) {
      showToast('同步失敗: ' + e.message, 'error');
    }
  });

  // History
  bindEvent('clearHistoryBtn', 'click', async () => {
    if (confirm(i18n.t('dialog.confirm') + ' 清空觀看歷史？')) {
      await mygo.call('HistoryService.ClearWatchHistory');
      state.history = [];
      renderHistory();
      showToast(i18n.t('toast.cleared_history'), 'success');
      updateTabCounts();
    }
  });

  // Modals
  bindEvent('validateClose', 'click', () => hideModal('validateModal'));
  document.querySelectorAll('.modal-overlay').forEach(m => {
    m.addEventListener('click', e => { if (e.target === m) m.classList.remove('show'); });
  });

  // Player controls
  bindEvent('playerCloseBtn', 'click', closePlayer);
  bindEvent('playerPlayPauseBtn', 'click', () => {
    mygo.call('PlayerService.TogglePause');
  });
  bindEvent('playerRewindBtn', 'click', () => {
    mygo.call('PlayerService.Seek', -10);
  });
  bindEvent('playerForwardBtn', 'click', () => {
    mygo.call('PlayerService.Seek', 10);
  });
  bindEvent('playerProgress', 'click', e => {
    const rect = e.target.getBoundingClientRect();
    const pct = (e.clientX - rect.left) / rect.width;
    mygo.call('PlayerService.GetStatus').then(s => {
      if (s.duration) mygo.call('PlayerService.Seek', s.duration * pct - (s.position || 0));
    });
  });
  bindEvent('playerVolumeSlider', 'input', e => {
    mygo.call('PlayerService.SetVolume', parseFloat(e.target.value));
  });
  const adSlider = document.getElementById('audioDelaySlider');
  if (adSlider) {
    bindEvent('audioDelaySlider', 'input', e => {
      mygo.call('PlayerService.SetAudioDelay', parseFloat(e.target.value));
    });
    adSlider.addEventListener('pointerdown', () => { audioDelayDragging = true; });
    window.addEventListener('pointerup', () => { audioDelayDragging = false; });
    adSlider.addEventListener('change', e => {
      mygo.call('PlayerService.SetAudioDelay', parseFloat(e.target.value));
      audioDelayDragging = false;
    });
  }
  bindEvent('playerMuteBtn', 'click', async () => {
    state.player.muted = !state.player.muted;
    mygo.call('PlayerService.SetVolume', state.player.muted ? 0 : state.player.volume);
  });
  bindEvent('playerFullscreenBtn', 'click', async () => {
    const full = await mygo.call('PlayerService.ToggleFullscreen');
    const btn = document.getElementById('playerFullscreenBtn');
    if (!btn) return;
    btn.classList.toggle('active', full);
    const enter = btn.querySelector('.fs-enter');
    const exit = btn.querySelector('.fs-exit');
    if (enter) enter.style.display = full ? 'none' : 'block';
    if (exit) exit.style.display = full ? 'block' : 'none';
    btn.setAttribute('aria-label', full ? '退出全螢幕' : '全螢幕');
  });
  bindEvent('playerOriginBtn', 'click', () => {
    // Back to our own video list (the view under the player), not the web.
    closePlayer();
  });
  bindEvent('playerSpeedBtn', 'click', () => {
    speedIdx = (speedIdx + 1) % SPEED_STEPS.length;
    const speed = SPEED_STEPS[speedIdx];
    const st = document.getElementById('speedText');
    if (st) st.textContent = speed + 'x';
    mygo.call('PlayerService.SetSpeed', speed);
  });

  // Bring the auto-hidden controls back on any activity over the player.
  const playerOverlay = document.getElementById('playerOverlay');
  if (playerOverlay) {
    playerOverlay.addEventListener('mousemove', () => { if (state.player.isOpen) pokeControls(); });
    playerOverlay.addEventListener('touchstart', () => { if (state.player.isOpen) pokeControls(); });
    playerOverlay.addEventListener('keydown', () => { if (state.player.isOpen) pokeControls(); });
  }

  // Quality menu
  const qualityBtn = document.getElementById('qualityBtn');
  const qualityMenu = document.getElementById('qualityMenu');
  if (qualityBtn && qualityMenu) {
    qualityBtn.addEventListener('click', () => {
      qualityMenu.classList.toggle('open');
      if (qualityMenu.classList.contains('open')) populateQualityMenu();
    });
    document.addEventListener('click', e => {
      if (!qualityMenu.contains(e.target)) qualityMenu.classList.remove('open');
    });
  }

  // Subtitle toggle (single on/off chip; language + dual mode set in Settings)
  const subtitleToggleBtn = document.getElementById('subtitleToggleBtn');
  if (subtitleToggleBtn) {
    subtitleToggleBtn.addEventListener('click', async e => {
      if (state.player.subtitleOn) {
        // 關閉字幕：保留 currentSubtitle，只讓後端清掉播放中的字幕
        mygo.call('PlayerService.SetSubtitle', '').catch(() => {});
        state.player.subtitleOn = false;
        updateSubtitleToggleUI(false);
      } else {
        // 開啟字幕：若 currentSubtitle 為空，先向後端確認目前狀態（autoEnable 可能還在跑）
        let key = state.player.currentSubtitle || '';
        if (!key) {
          try {
            const cur = await mygo.call('PlayerService.GetCurrentSubtitle');
            key = cur || '';
          } catch (err) {
            key = '';
          }
        }
        if (!key) {
          showToast('沒有可用的字幕', 'info', 2000);
          return;
        }
        mygo.call('PlayerService.SetSubtitle', key).then(() => {
          state.player.subtitleOn = true;
          state.player.currentSubtitle = key;
          updateSubtitleToggleUI(true);
        }).catch(() => {
          showToast('字幕載入失敗，請稍後再試', 'error', 3000);
        });
      }
    });
  }

  // Volume slider
  bindEvent('volumeSlider', 'input', e => {
    const vv = document.getElementById('volumeValue');
    if (vv) vv.textContent = e.target.value + '%';
  });
  bindEvent('llmTemperature', 'input', e => {
    const tv = document.getElementById('llmTemperatureValue');
    if (tv) tv.textContent = e.target.value;
  });

  // Keyboard shortcuts
  document.addEventListener('keydown', e => {
    if (state.player.isOpen) {
      const ae = document.activeElement;
      const onSlider = ae && ae.tagName === 'INPUT' && ae.type === 'range';
      switch (e.key) {
        case ' ': case 'k': e.preventDefault(); mygo.call('PlayerService.TogglePause'); break;
        // Left/right: seek ±10s — but when a slider (delay/volume) has focus,
        // let the native range input handle the arrows instead.
        case 'ArrowLeft':
          if (onSlider) return;
          e.preventDefault(); mygo.call('PlayerService.Seek', -10); break;
        case 'ArrowRight':
          if (onSlider) return;
          e.preventDefault(); mygo.call('PlayerService.Seek', 10); break;
        // Up/down: volume ±5 (native range also handles the focused slider).
        case 'ArrowUp':
          if (onSlider) return;
          e.preventDefault(); mygo.call('PlayerService.SetVolume', Math.min(100, (state.player.volume || 0) + 5)); break;
        case 'ArrowDown':
          if (onSlider) return;
          e.preventDefault(); mygo.call('PlayerService.SetVolume', Math.max(0, (state.player.volume || 0) - 5)); break;
        case 'm': e.preventDefault(); document.getElementById('playerMuteBtn').click(); break;
        case 'f': e.preventDefault(); document.getElementById('playerFullscreenBtn').click(); break;
        case 'Escape': closePlayer(); break;
      }
    }
    if (e.key === '/' && document.activeElement !== searchInput) {
      e.preventDefault();
      searchInput.focus();
    }
  });

  // Channel pagers
  bindChannel();
  bindSearchPager();
  bindKwDropdown();

  // 發布時間最近排序按鈕（初始為禁用，待 6 頁全載入後才亮起）
  const sortPublishedBtn = document.getElementById('sortPublishedBtn');
  if (sortPublishedBtn) {
    sortPublishedBtn.disabled = true;
    sortPublishedBtn.classList.remove('sort-ready');
    sortPublishedBtn.addEventListener('click', sortVideosByPublished);
  }

  // Auto-focus search input
  searchInput.focus();

  console.log('=== YTGo JS initialization complete ===');
});

function populateQualityMenu() {
  const dropdown = document.getElementById('qualityDropdown');
  if (!state.player.qualities.length) return;
  dropdown.innerHTML = state.player.qualities.map(q => `
    <div class="quality-item ${q.active ? 'active' : ''}" data-quality="${q.id}">
      <span>${q.label}</span>
      <span>${q.codec}</span>
    </div>
  `).join('');
  dropdown.querySelectorAll('.quality-item').forEach(item => {
    item.addEventListener('click', () => {
      const q = state.player.qualities.find(x => x.id === item.dataset.quality);
      if (q) {
        mygo.call('PlayerService.SetQuality', q.id);
        qualityMenu.classList.remove('open');
      }
    });
  });
}

// Short labels: h=手動(m), a=自動; lang code -> 一碼


function updateSubtitleToggleUI(on) {
  const btn = document.getElementById('subtitleToggleBtn');
  if (!btn) return;
  if (on) {
    btn.classList.add('active');
    btn.title = '關閉字幕';
  } else {
    btn.classList.remove('active');
    btn.title = '開啟字幕';
  }
}

// Select a subtitle by key ("m:zh-Hant", "a:en", or "" = off).
function selectSubtitle(key) {
  state.player.currentSubtitle = key || null;
  if (key === '') {
    mygo.call('PlayerService.SetSubtitle', '').catch(() => {});
    return;
  }
  const label = subtitleLabelFor(key);
  mygo.call('PlayerService.SetSubtitle', key)
    .then(() => showToast('已切換字幕：' + label, 'success', 2000))
    .catch(e => showToast('字幕載入失敗：' + ((e && e.message) ? e.message : e), 'error', 4000));
}

function subtitleLabelFor(key) {
  const [type, lang] = (key || '').split(':');
  const fam = (lang || '').toLowerCase().replace(/-.*/, '');
  const famName = { zh: '中文', en: '英文', ja: '日文', es: '西班牙文' }[fam] || lang;
  return (type === 'm' ? '手動' : '自動') + famName + '字幕';
}

// Update the "subtitle cache" status in settings (count / size).
async function updateSubtitlesStatus() {
  try {
    const s = await mygo.call('SettingsService.SubtitleStats');
    const el = document.getElementById('subtitlesStatus');
    if (el) el.textContent = `${s.count} 筆 / ${s.size_mb} MB`;
  } catch (e) { /* ignore */ }
}
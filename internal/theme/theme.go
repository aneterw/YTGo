package theme

const DarkCSS = `:root {
  --bg-primary: #0d1117;
  --bg-secondary: #161b22;
  --bg-tertiary: #21262d;
  --bg-card: #161b22;
  --bg-hover: #21262d;
  --bg-active: #30363d;
  --fg-primary: #e6edf3;
  --fg-secondary: #8b949e;
  --fg-muted: #6e7681;
  --accent: #58a6ff;
  --accent-hover: #79b8ff;
  --accent-muted: #1f6feb;
  --accent-contrast: #000000;
  --border: #30363d;
  --border-hover: #484f58;
  --success: #3fb950;
  --warning: #d29922;
  --error: #f85149;
  --glass-bg: rgba(22, 27, 34, 0.8);
  --glass-border: rgba(48, 54, 61, 0.5);
  --shadow: rgba(0, 0, 0, 0.4);
  --shadow-hover: rgba(0, 0, 0, 0.6);
  --input-bg: #0d1117;
  --input-border: #30363d;
  --input-focus: #58a6ff;
  --scrollbar-thumb: #484f58;
  --scrollbar-track: #161b22;
}`

const LightCSS = `:root {
  --bg-primary: #c2bba8;
  --bg-secondary: #d2cbb9;
  --bg-tertiary: #b9b29e;
  --bg-card: #ede8da;
  --bg-hover: #dad3c1;
  --bg-active: #c8c0ac;
  --fg-primary: #2e2b24;
  --fg-secondary: #575143;
  --fg-muted: #7b7462;
  --accent: #8a5a32;
  --accent-hover: #74492a;
  --accent-muted: #8a5a32;
  --accent-contrast: #ffffff;
  --border: #aba38e;
  --border-hover: #8f876f;
  --success: #4f7a43;
  --warning: #9a6b18;
  --error: #a83f36;
  --glass-bg: rgba(237, 232, 218, 0.88);
  --glass-border: rgba(171, 163, 142, 0.6);
  --shadow: rgba(63, 54, 37, 0.12);
  --shadow-hover: rgba(63, 54, 37, 0.18);
  --input-bg: #f3efe5;
  --input-border: #aba38e;
  --input-focus: #8a5a32;
  --scrollbar-thumb: #a79f88;
  --scrollbar-track: #d2cbb9;
}`

const CommonCSS = `
* {
  box-sizing: border-box;
  margin: 0;
  padding: 0;
}

html, body {
  height: 100%;
  font-family: "Microsoft JhengHei", "Microsoft YaHei", "PingFang TC", "PingFang SC", "Hiragino Sans", "Segoe UI", system-ui, sans-serif;
  background: var(--bg-primary);
  color: var(--fg-primary);
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
  text-rendering: optimizeLegibility;
}

a {
  color: var(--accent);
  text-decoration: none;
}

a:hover {
  text-decoration: underline;
}

button {
  font-family: inherit;
  cursor: pointer;
  border: none;
  background: none;
}

input, select, textarea {
  font-family: inherit;
  font-size: inherit;
}

::-webkit-scrollbar {
  width: 8px;
  height: 8px;
}

::-webkit-scrollbar-track {
  background: var(--scrollbar-track);
}

::-webkit-scrollbar-thumb {
  background: var(--scrollbar-thumb);
  border-radius: 4px;
}

::-webkit-scrollbar-thumb:hover {
  background: var(--border-hover);
}

.glass {
  background: var(--glass-bg);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border: 1px solid var(--glass-border);
  border-radius: 12px;
  box-shadow: 0 4px 24px var(--shadow);
}

.glass-hover:hover {
  box-shadow: 0 8px 32px var(--shadow-hover);
  border-color: var(--border-hover);
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 10px 20px;
  font-size: 14px;
  font-weight: 600;
  border-radius: 8px;
  transition: all 0.15s ease;
}

.btn-primary {
  background: var(--accent);
  color: white;
}

.btn-primary:hover {
  background: var(--accent-hover);
}

.btn-secondary {
  background: var(--bg-tertiary);
  color: var(--fg-primary);
  border: 1px solid var(--border);
}

.btn-secondary:hover {
  background: var(--bg-hover);
  border-color: var(--border-hover);
}

.btn-ghost {
  background: transparent;
  color: var(--fg-secondary);
}

.btn-ghost:hover {
  background: var(--bg-hover);
  color: var(--fg-primary);
}

.input {
  width: 100%;
  padding: 12px 16px;
  font-size: 14px;
  background: var(--input-bg);
  border: 2px solid var(--input-border);
  border-radius: 10px;
  color: var(--fg-primary);
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.input:focus {
  outline: none;
  border-color: var(--input-focus);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--input-focus) 20%, transparent);
}

.input::placeholder {
  color: var(--fg-muted);
}

.card {
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: 12px;
  overflow: hidden;
  transition: transform 0.2s ease, border-color 0.2s ease, box-shadow 0.2s ease;
}

.card:hover {
  transform: translateY(-2px);
  border-color: var(--border-hover);
  box-shadow: 0 8px 24px var(--shadow-hover);
}

.badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  font-size: 11px;
  font-weight: 600;
  border-radius: 4px;
  background: var(--bg-tertiary);
  color: var(--fg-secondary);
}

.badge-primary {
  background: var(--accent);
  color: white;
}

.toast {
  position: fixed;
  bottom: 24px;
  right: 24px;
  padding: 14px 20px;
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: 10px;
  box-shadow: 0 8px 32px var(--shadow);
  z-index: 10000;
  animation: slideIn 0.3s ease;
}

.toast.success {
  border-left: 4px solid var(--success);
}

.toast.error {
  border-left: 4px solid var(--error);
}

.toast.warning {
  border-left: 4px solid var(--warning);
}

@keyframes slideIn {
  from {
    opacity: 0;
    transform: translateY(20px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.6);
  backdrop-filter: blur(4px);
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  animation: fadeIn 0.2s ease;
}

.modal {
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: 16px;
  padding: 24px;
  max-width: 480px;
  width: 90%;
  max-height: 80vh;
  overflow-y: auto;
  animation: scaleIn 0.2s ease;
}

@keyframes fadeIn {
  from { opacity: 0; }
  to { opacity: 1; }
}

@keyframes scaleIn {
  from { opacity: 0; transform: scale(0.95); }
  to { opacity: 1; transform: scale(1); }
}

.spinner {
  display: inline-block;
  width: 20px;
  height: 20px;
  border: 2px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.skeleton {
  background: linear-gradient(90deg, var(--bg-tertiary) 25%, var(--bg-hover) 50%, var(--bg-tertiary) 75%);
  background-size: 200% 100%;
  animation: shimmer 1.5s infinite;
  border-radius: 8px;
}

@keyframes shimmer {
  0% { background-position: 200% 0; }
  100% { background-position: -200% 0; }
}

:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

::selection {
  background: var(--accent);
  color: white;
}
`

func GetCSS(theme string) string {
	switch theme {
	case "light":
		return LightCSS + CommonCSS
	case "dark":
		fallthrough
	default:
		return DarkCSS + CommonCSS
	}
}
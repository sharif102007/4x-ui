// 4x-ui is intentionally English-only. These helpers remain as compatibility
// shims for older templates, but they never inspect browser locale, set a
// language cookie, or reload the page.
const supportLangs = [
  { name: 'English', value: 'en-US', icon: '🇺🇸' },
];
function getLang() { return 'en-US'; }
function setLang(_) { return 'en-US'; }
function isSupportLang(lang) { return lang === 'en-US'; }

import { writable, readable } from 'svelte/store';
import en from './locales/en.js';
import fa from './locales/fa.js';

export const messages = { fa, en };

/**
 * @template {string} Choice
 * @param {string} key
 * @param {Choice[]} allowed
 * @param {Choice} fallback
 * @param {(value: Choice) => void} apply
 */
function preference(key, allowed, fallback, apply) {
  let stored = null;
  try { stored = localStorage.getItem(key); } catch { /* Storage can be disabled. */ }
  const state = writable(allowed.find((value) => value === stored) ?? fallback);
  state.subscribe(apply);
  return {
    subscribe: state.subscribe,
    /** @param {string} value */
    set(value) {
      const choice = allowed.find((candidate) => candidate === value);
      if (choice === undefined) return;
      state.set(choice);
      try { localStorage.setItem(key, value); } catch { /* Keep the in-memory choice. */ }
    },
  };
}

const browserLanguage = navigator.language?.split('-')[0]?.toLowerCase();
/** @type {(keyof typeof messages)[]} */
const languages = ['fa', 'en'];
export const language = preference('qq-language', languages, browserLanguage === 'fa' ? 'fa' : 'en', (value) => {
  document.documentElement.lang = value;
  document.documentElement.dir = value === 'fa' ? 'rtl' : 'ltr';
  document.title = messages[value].brand;
});

const systemTheme = matchMedia('(prefers-color-scheme: dark)');
let selectedTheme = 'system';
function applyTheme() {
  document.documentElement.dataset.theme = selectedTheme === 'system'
    ? (systemTheme.matches ? 'dark' : 'light')
    : selectedTheme;
}
export const theme = preference('qq-theme', ['system', 'light', 'dark'], 'system', (value) => {
  selectedTheme = value;
  applyTheme();
});
systemTheme.addEventListener('change', applyTheme);
export const effectiveTheme = readable(document.documentElement.dataset.theme, (set) => {
  const update = () => set(document.documentElement.dataset.theme ?? 'light');
  const unsubscribe = theme.subscribe(update);
  systemTheme.addEventListener('change', update);
  return () => { unsubscribe(); systemTheme.removeEventListener('change', update); };
});

/** @param {number} value @param {keyof typeof messages} lang */
export function formatNumber(value, lang) {
  return new Intl.NumberFormat(lang === 'fa' ? 'fa-IR-u-nu-arabext' : 'en-u-nu-latn').format(value);
}

/** @param {string | number | Date} value @param {keyof typeof messages} lang */
export function formatDate(value, lang) {
  return new Intl.DateTimeFormat(lang === 'fa' ? 'fa-IR-u-ca-persian-nu-arabext' : 'en-u-ca-gregory-nu-latn', {
    dateStyle: 'medium',
  }).format(new Date(value));
}

import { useSyncExternalStore } from 'react';
import { setFormatLocale } from '@/lib/format';
import en from './messages/en.json';

/**
 * The languages of the payer pages. English is bundled; another one is loaded
 * when it is needed. A text is a key of messages/en.json.
 */
export type TextKey = keyof typeof en;
export type Translate = (key: TextKey, values?: Record<string, string | number>) => string;

type Messages = Record<TextKey, string>;

const LANGUAGES = {
  en: { name: 'English', load: () => Promise.resolve({ default: en as Messages }) },
  fr: { name: 'Français', load: () => import('./messages/fr.json') },
  ar: { name: 'العربية', rtl: true, load: () => import('./messages/ar.json') },
  pt: { name: 'Português', load: () => import('./messages/pt.json') },
  sw: { name: 'Kiswahili', load: () => import('./messages/sw.json') },
  am: { name: 'አማርኛ', load: () => import('./messages/am.json') },
} satisfies Record<string, { name: string; rtl?: boolean; load: () => Promise<{ default: Messages }> }>;

export type Language = keyof typeof LANGUAGES;
export const languages = Object.entries(LANGUAGES).map(([code, l]) => ({ code: code as Language, name: l.name }));

const STORAGE_KEY = 'easypay-language';
const CHANGE = 'payer:language';

const isLanguage = (v: string | null | undefined): v is Language => Boolean(v && v in LANGUAGES);

let current: { language: Language; messages: Messages } = { language: 'en', messages: en };

/** The language picked before, or else the first of the browser's that we have. */
function preferred(): Language {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (isLanguage(saved)) return saved;
  } catch {
    // No storage: the browser's languages decide.
  }
  return navigator.languages.map((l) => l.split('-')[0]).find(isLanguage) ?? 'en';
}

async function show(language: Language) {
  const { default: messages } = await LANGUAGES[language].load();
  current = { language, messages };
  const html = document.documentElement;
  html.lang = language;
  html.dir = 'rtl' in LANGUAGES[language] ? 'rtl' : 'ltr';
  // The payer's own region, e.g. fr-SN; Western digits, as wallets show them.
  const region = navigator.languages.find((l) => l.startsWith(`${language}-`)) ?? language;
  setFormatLocale(new Intl.Locale(region, { numberingSystem: 'latn' }).toString());
  window.dispatchEvent(new Event(CHANGE));
}

/** Called once before the first render, so that the page never changes language on screen. */
export async function startLanguage() {
  await show(preferred()).catch(() => undefined); // English is there
}

export async function setLanguage(language: Language) {
  await show(language);
  try {
    localStorage.setItem(STORAGE_KEY, language);
  } catch {
    // It lasts for this page only.
  }
}

const translate =
  (messages: Messages): Translate =>
  (key, values = {}) =>
    messages[key].replace(/\{(\w+)\}/g, (whole, name: string) => (name in values ? String(values[name]) : whole));

function subscribe(onChange: () => void) {
  window.addEventListener(CHANGE, onChange);
  return () => window.removeEventListener(CHANGE, onChange);
}

export function useText(): { t: Translate; language: Language } {
  const { language, messages } = useSyncExternalStore(subscribe, () => current);
  return { t: translate(messages), language };
}

/** A country's name in the page's language. */
export function countryName(iso2: string, fallback: string, language: Language): string {
  try {
    return new Intl.DisplayNames([language], { type: 'region', fallback: 'none' }).of(iso2) ?? fallback;
  } catch {
    return fallback;
  }
}

import i18next from 'i18next'
import { initReactI18next } from 'react-i18next'
import { de } from './de'
import { en } from './en'

export const languages = { de: 'Deutsch', en: 'English' }
export type Language = keyof typeof languages

const storageKey = 'beekeeper.language'

function initialLanguage(): Language {
  const chosen = localStorage.getItem(storageKey)
  if (chosen === 'de' || chosen === 'en') return chosen
  return navigator.languages.find((l) => /^(de|en)\b/.test(l))?.startsWith('de') ? 'de' : 'en'
}

declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'app'
    resources: { app: typeof en }
  }
}

i18next.on('languageChanged', (language) => {
  document.documentElement.lang = language
})

void i18next.use(initReactI18next).init({
  lng: initialLanguage(),
  fallbackLng: 'en',
  defaultNS: 'app',
  resources: { de: { app: de }, en: { app: en } },
  interpolation: { escapeValue: false }, // React escapes
})

export function setLanguage(language: Language) {
  localStorage.setItem(storageKey, language)
  void i18next.changeLanguage(language)
}

import type { TFunction } from 'i18next'
import { ApiError, NetworkError } from '../api/client'
import { en } from '../i18n/en'

export function problemText(t: TFunction, code: string): string {
  return code in en.problem && code !== 'other' ? t(`problem.${code as 'invalid'}`) : t('problem.other', { code })
}

export function errorText(t: TFunction, error: unknown): string {
  if (error instanceof NetworkError) return t('problem.offline')
  return problemText(t, error instanceof ApiError ? error.code : 'internal')
}

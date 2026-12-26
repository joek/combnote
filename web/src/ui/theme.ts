import { useState } from 'react'

export const themes = ['auto', 'light', 'dark'] as const
export type Theme = (typeof themes)[number]

/** The colours on this device. public/theme.js applies them at the start. */
export function useTheme(): [Theme, (theme: Theme) => void] {
  const [theme, setTheme] = useState(() => (document.documentElement.dataset.theme ?? 'auto') as Theme)
  return [
    theme,
    (next) => {
      document.documentElement.dataset.theme = next
      localStorage.setItem('beekeeper.theme', next)
      setTheme(next)
    },
  ]
}

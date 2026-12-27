import type { ReactNode } from 'react'

const icon = (children: ReactNode) =>
  function Icon() {
    return (
      <svg className="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        {children}
      </svg>
    )
  }

export const HiveIcon = icon(<><path d="M4 6h16l-1-2.5H5z" /><rect x="5" y="6" width="14" height="6.5" /><rect x="5" y="12.5" width="14" height="6.5" /><path d="M10 16.5h4M3.5 21.5h17" /></>)
export const PlaceIcon = icon(<><path d="M12 21.5s7-6.2 7-11.5a7 7 0 0 0-14 0c0 5.3 7 11.5 7 11.5z" /><circle cx="12" cy="10" r="2.5" /></>)
export const TaskIcon = icon(<><path d="M3.5 6l1.5 1.5L8 4.5M3.5 13l1.5 1.5L8 11.5M3.5 20l1.5 1.5L8 18.5" /><path d="M12 6h8.5M12 13h8.5M12 20h8.5" /></>)
export const ScanIcon = icon(<><path d="M3.5 8V3.5H8M16 3.5h4.5V8M20.5 16v4.5H16M8 20.5H3.5V16" /><path d="M8 8h3v3H8zM13.5 8H16M8 16h2.5M13.5 12v4H16" /></>)
export const SettingsIcon = icon(<><path d="M4 7h9M19 7h1M4 17h1M11 17h9" /><circle cx="16" cy="7" r="2.5" /><circle cx="8" cy="17" r="2.5" /></>)
export const LogoutIcon = icon(<><path d="M14 4H6v16h8" /><path d="M10.5 12H21M17 8l4 4-4 4" /></>)
export const AdminIcon = icon(<><path d="M12 3l7.5 3v5.5c0 4.5-3 7.7-7.5 9.5-4.5-1.8-7.5-5-7.5-9.5V6z" /><path d="M9 12l2 2 4-4" /></>)
export const BackIcon = icon(<path d="M15 5l-7 7 7 7" />)
export const PlusIcon = icon(<path d="M12 5v14M5 12h14" />)
export const CheckIcon = icon(<path d="M5 12.5l4.5 4.5L19 7.5" />)
export const SyncIcon = icon(<><path d="M20 11a8 8 0 0 0-14.5-3.5L4 9M4 13a8 8 0 0 0 14.5 3.5L20 15" /><path d="M4 4.5V9h4.5M20 19.5V15h-4.5" /></>)
export const OfflineIcon = icon(<><path d="M7 18.5h10a4 4 0 0 0 1.5-7.7A6 6 0 0 0 9 7M6.2 9.6A4.5 4.5 0 0 0 7 18.5" /><path d="M4 4l16 16" /></>)
export const WarnIcon = icon(<><path d="M12 4l9.5 16h-19z" /><path d="M12 10v4.5M12 17.2v.1" /></>)
export const ClockIcon = icon(<><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5V12l3 2" /></>)
export const CameraIcon = icon(<><path d="M3.5 8h4L9 5h6l1.5 3h4v11.5h-17z" /><circle cx="12" cy="13.5" r="3.5" /></>)
export const ImageIcon = icon(<><rect x="3.5" y="4.5" width="17" height="15" rx="1.5" /><circle cx="8.5" cy="9.5" r="1.5" /><path d="M4 17l5-4.5 3.5 3 3-2.5 4.5 4" /></>)

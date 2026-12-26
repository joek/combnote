import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { View } from '../data/store'
import { useTenant } from '../ui/context'
import { byName } from '../ui/format'
import { HiveStack } from '../ui/HiveStack'
import { WarnIcon } from '../ui/icons'
import { Pending } from '../ui/Page'

export function HiveList({ hives }: { hives: View<'hive'>[] }) {
  const { t } = useTranslation()
  const { id: tenantId } = useTenant()
  return (
    <ul className="hive-grid">
      {[...hives].sort(byName).map((h) => (
        <li key={h.id}>
          <Link className="hive-card" to={`/t/${tenantId}/hives/${h.id}`}>
            <HiveStack brood={h.broodState} honey={h.honeyState} />
            <strong>{h.name}</strong>
            <span className="muted">{h.status === 'active' ? h.kind && t(`hive.kinds.${h.kind}`) : t(`hive.statuses.${h.status}`)}</span>
            {[h.broodState, h.honeyState].some((s) => s?.status === 'unexplained') && (
              <span className="hive-warning" title={t('hive.unexplained')}>
                <WarnIcon />
                <span className="hidden">{t('hive.unexplained')}</span>
              </span>
            )}
          </Link>
          <Pending view={h} />
        </li>
      ))}
    </ul>
  )
}

import { useLocation } from 'react-router-dom'
import { ORG_CONFIGS, type OrgConfig } from '../theme/orgs'
import type { OrgId } from '../types'

export function useOrg(): OrgConfig | null {
  const location = useLocation()
  const path = location.pathname

  const entries = Object.values(ORG_CONFIGS)
  const match = entries.find((cfg) => path.startsWith(cfg.route))
  return match ?? null
}

export function useOrgById(orgId: OrgId): OrgConfig {
  return ORG_CONFIGS[orgId]
}

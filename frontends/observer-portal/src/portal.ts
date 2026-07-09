import type { OrgId } from './types'

/**
 * Ο οργανισμός στον οποίο ανήκει ΑΥΤΟ το portal.
 * Είναι το ΜΟΝΟ σημείο που διαφοροποιεί τον κοινό κώδικα (Login, auth, layout)
 * ανά portal. Κάθε ξεχωριστό app ορίζει το δικό του.
 */
export const PORTAL_ORG: OrgId = 'observer'

import { readFileSync } from 'node:fs'
import { execSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

// Seed-robust citizen lookup. Instead of hard-coding ΑΦΜ (which drift every time the
// deterministic generator changes), specs resolve a citizen by USE-CASE from the file
// seed-all.sh writes: deploy/.showcase-scenarios. Each showcase farmer demonstrates
// exactly one scenario, so a spec asks for e.g. scenarioCitizen('TAX_NONCOMPLIANT')
// and always gets a citizen that currently exists in Taxisnet with a valid password.
//
// The password embeds the birth year as its last 4 digits (gen-citizens.sh formula
// `${flat}${symbol}${birth}`), so the registration form's «Έτος γέννησης» is derivable
// without a second source. officialHa/declaredHa drive the ΕΑΕ penalty/exclusion tiers.

const __dir = path.dirname(fileURLToPath(import.meta.url))
const SCENARIOS_FILE =
  process.env.OPEKEPE_SCENARIOS_FILE ??
  path.resolve(__dir, '../../../../deploy/.showcase-scenarios')

export interface ScenarioCitizen {
  afm: string
  password: string
  name: string
  birthYear: string
  scenario: string
  officialHa: number
  declaredHa: number
  compliant: boolean
}

// scenarioCitizens(tag) → every seeded showcase citizen for a use-case, in seed order.
export function scenarioCitizens(tag: string): ScenarioCitizen[] {
  const out: ScenarioCitizen[] = []
  for (const raw of readFileSync(SCENARIOS_FILE, 'utf8').split('\n')) {
    const l = raw.trim()
    if (!l || l.startsWith('#')) continue
    const f = l.split(/\s+/)
    // The scenario tag is the first ALL-CAPS ASCII token after ΑΦΜ+password (Greek
    // names never match; schemes are bracketed JSON; "compliant" is lower-case). Digits
    // are part of the tag (PENALTY_50, PENALTY_100), so include 0-9.
    let si = -1
    for (let i = 2; i < f.length; i++) {
      if (/^[A-Z][A-Z0-9_]+$/.test(f[i])) { si = i; break }
    }
    if (si < 0 || f[si] !== tag) continue
    out.push({
      afm: f[0],
      password: f[1],
      name: f.slice(2, si).join(' '),
      birthYear: f[1].match(/(\d{4})$/)?.[1] ?? '',
      scenario: f[si],
      officialHa: parseFloat(f[si + 1]),
      declaredHa: parseFloat(f[si + 2]),
      compliant: f[si + 3] === 'compliant',
    })
  }
  return out
}

// scenarioCitizen(tag, index=0) → the Nth showcase citizen for a use-case. Higher
// indices give "fresh" citizens (not yet registered on-chain by an earlier run).
export function scenarioCitizen(tag: string, index = 0): ScenarioCitizen {
  const all = scenarioCitizens(tag)
  const c = all[index]
  if (!c) throw new Error(`scenario ${tag}[${index}] not found in ${SCENARIOS_FILE} (have ${all.length})`)
  return c
}

export interface DeclarableParcel {
  parcelId: string
  hectares: string // ΛΠΙΣ-truth eligible hectares, as the form-field string
  landUseCode: 'AC' | 'PC' | 'PG'
}

// Περιφέρεια land_category → φόρμα landUseCode (AC αρόσιμη / PC μόνιμη / PG βοσκότοπος).
function landUse(category: string): 'AC' | 'PC' | 'PG' {
  if (category.startsWith('PERMANENT')) return 'PC'
  if (category.startsWith('PASTURE')) return 'PG'
  return 'AC'
}

// entitlementParcels(afm) → the citizen's REAL ΛΠΙΣ/Regional parcels (ENTITLEMENT
// view, eligible_ha>0), read straight from regional-db. Declaring fabricated parcelIds
// silently yields 0ha → universal exclusion (see feedback_e2e_needs_real_registry_parcelids),
// so specs must always declare a citizen's own registry parcels.
export function entitlementParcels(afm: string): DeclarableParcel[] {
  const sql =
    `SELECT parcel_id||'|'||eligible_ha||'|'||land_category FROM land_parcels ` +
    `WHERE afm='${afm}' AND view='ENTITLEMENT' AND eligible_ha>0 ORDER BY parcel_id`
  const out = execSync(
    `docker exec regional-db-1 psql -U opekepe -d regional -tAc "${sql}"`,
    { encoding: 'utf8', timeout: 15_000 },
  )
  return out
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => {
      const [parcelId, ha, cat] = l.split('|')
      return { parcelId, hectares: String(parseFloat(ha)), landUseCode: landUse(cat) }
    })
}

export interface SubsidyParcel {
  parcelId: string
  hectares: string
  landType: 'ARABLE' | 'PERMANENT_CROPS' | 'PASTURE'
  municipality: string
}

// Περιφέρεια land_category → SubsidyForm landType (ARABLE / PERMANENT_CROPS / PASTURE).
function subsidyLandType(category: string): 'ARABLE' | 'PERMANENT_CROPS' | 'PASTURE' {
  if (category.startsWith('PERMANENT')) return 'PERMANENT_CROPS'
  if (category.startsWith('PASTURE')) return 'PASTURE'
  return 'ARABLE'
}

// subsidyParcels(afm) → the citizen's REAL parcels for the ΕΑΕ form (SUBSIDY view),
// carrying municipality + landType, declared at the validated ΛΠΙΣ hectares (zero-diff).
export function subsidyParcels(afm: string): SubsidyParcel[] {
  const sql =
    `SELECT parcel_id||'|'||validated_ha||'|'||land_category||'|'||municipality FROM land_parcels ` +
    `WHERE afm='${afm}' AND view='SUBSIDY' AND validated_ha>0 ORDER BY parcel_id`
  const out = execSync(
    `docker exec regional-db-1 psql -U opekepe -d regional -tAc "${sql}"`,
    { encoding: 'utf8', timeout: 15_000 },
  )
  return out
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => {
      const [parcelId, ha, cat, mun] = l.split('|')
      return { parcelId, hectares: String(parseFloat(ha)), landType: subsidyLandType(cat), municipality: mun }
    })
}

// fillSubsidyParcel — συμπληρώνει ένα τεμάχιο στη φόρμα ΕΑΕ σεβόμενο το γεγονός ότι
// δήμος και κατηγορία γης έρχονται ΑΥΤΟΜΑΤΑ από το επίσημο μητρώο μόλις αναγνωριστεί
// ο ΑΤΑΚ (τότε τα πεδία κλειδώνουν). Για τεμάχια του μητρώου επαληθεύει ότι η αυτόματη
// τιμή ταυτίζεται με το ίδιο το μητρώο — δηλαδή ελέγχει ακριβώς αυτό που έσπαγε: ότι
// τα στοιχεία δεν χάνονται ούτε αλλοιώνονται. Για άγνωστα τεμάχια πέφτει πίσω σε
// κανονική πληκτρολόγηση.
//
// Ο ΑΤΑΚ και ο δήμος γράφονται ΜΕ κενά γύρω τους, όπως φτάνουν από επικόλληση — αν
// πάψουν να καθαρίζονται, το τεμάχιο δεν ταιριάζει με το ΛΠΙΣ και η αίτηση καταλήγει
// σιωπηλά σε μηδενικό ποσό.
export async function fillSubsidyParcel(
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  page: any,
  index: number,
  parcel: SubsidyParcel,
): Promise<void> {
  await page.locator(`#parcel-${index}-id`).fill(` ${parcel.parcelId}  `, { timeout: 20_000 })
  await page.locator(`#parcel-${index}-ha`).fill(parcel.hectares)

  const typeField = page.locator(`#parcel-${index}-type`)
  if (await typeField.isDisabled()) {
    if ((await typeField.inputValue()) !== parcel.landType) {
      throw new Error(
        `parcel ${parcel.parcelId}: auto-filled land type "${await typeField.inputValue()}" != registry "${parcel.landType}"`,
      )
    }
  } else {
    await typeField.selectOption(parcel.landType)
  }

  const munField = page.locator(`#parcel-${index}-mun`)
  if (await munField.isEditable()) {
    await munField.fill(` ${parcel.municipality} `)
  } else if ((await munField.inputValue()) !== parcel.municipality) {
    throw new Error(
      `parcel ${parcel.parcelId}: auto-filled municipality "${await munField.inputValue()}" != registry "${parcel.municipality}"`,
    )
  }
}

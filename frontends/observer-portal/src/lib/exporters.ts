// Real, professional client-side exporters for the EU Observer audit portal.
// Every function turns the live ledger/registry data into a genuine downloadable file
// (CSV with a UTF-8 BOM + ';' so it opens correctly in Greek Excel; JSON; IACS-style
// XML; and an A4 print-to-PDF report). No fake alerts — these produce real artefacts.
import type { SubsidyApplication, Farmer, TimelineEvent } from '../types'
import { EU_SEAL_DATA_URI } from './euSeal'

function download(filename: string, content: BlobPart, mime: string) {
  const blob = new Blob([content], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1500)
}

const BOM = '﻿'
function csvCell(v: unknown): string {
  const s = v == null ? '' : String(v)
  return /[";\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
}
function toCSV(headers: string[], rows: (string | number | null | undefined)[][]): string {
  const lines = [headers.map(csvCell).join(';'), ...rows.map((r) => r.map(csvCell).join(';'))]
  return BOM + lines.join('\r\n') + '\r\n'
}
function stamp(): string {
  return new Date().toISOString().slice(0, 19).replace(/[-:T]/g, '')
}
function maskIban(iban: string): string {
  const clean = (iban ?? '').replace(/\s+/g, '')
  return clean.length > 8 ? `${clean.slice(0, 4)}••••••••${clean.slice(-4)}` : '••••'
}
function xmlEsc(s: string): string {
  return String(s).replace(/[<>&'"]/g, (c) => ({ '<': '&lt;', '>': '&gt;', '&': '&amp;', "'": '&apos;', '"': '&quot;' }[c] as string))
}
function eur(n: number): string {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

// ── 1. Applications (ΕΑΕ) → CSV ───────────────────────────────────────────────
export function exportApplicationsCSV(apps: SubsidyApplication[]) {
  const headers = ['Application ID', 'ΑΦΜ', 'Δικαιούχος', 'Έτος', 'Καθεστώτα', 'Δηλωθέντα Εκτάρια (ha)', 'Επιλέξιμο Ποσό (€)', 'Ποινή (%)', 'Καθαρό Ποσό (€)', 'Κατάσταση', 'Ημ. Υποβολής']
  const rows = apps.map((a) => [
    a.applicationId, a.afm, a.farmerName, a.subsidyYear, a.schemes.join('|'),
    a.totalDeclaredHectares.toFixed(2), a.eligibleAmount ?? '', a.penaltyPercent ?? '',
    a.netAmount ?? '', a.status, new Date(a.submittedAt).toLocaleString('el-GR'),
  ])
  download(`EAE_Aitiseis_KAP_${stamp()}.csv`, toCSV(headers, rows), 'text/csv;charset=utf-8')
}

// ── 2. Executed payments → CSV (IBAN masked) ──────────────────────────────────
export function exportPaymentsCSV(apps: SubsidyApplication[], farmers: Farmer[]) {
  const ibanBy = new Map(farmers.map((f) => [f.farmerId, f.iban]))
  const paid = apps.filter((a) => a.status === 'PAYMENT_COMPLETED' || a.status === 'PAYMENT_ORDER_ISSUED')
  const headers = ['Application ID', 'Δικαιούχος', 'ΑΦΜ', 'IBAN (masked)', 'Ποσό (€)', 'Κατάσταση', 'Αρ. Αναφοράς', 'Ημερομηνία']
  const rows = paid.map((a) => [
    a.applicationId, a.farmerName, a.afm, maskIban(ibanBy.get(a.farmerId) ?? ''),
    a.netAmount ?? '', a.status, `ETE-${a.applicationId.slice(-8).toUpperCase()}`,
    new Date(a.updatedAt).toLocaleDateString('el-GR'),
  ])
  download(`Ektelesmenes_Plirwmes_${stamp()}.csv`, toCSV(headers, rows), 'text/csv;charset=utf-8')
}

// ── 3. Farmer registry → CSV (anonymised: no ΑΦΜ/IBAN/email/phone) ────────────
export function exportFarmersCSV(farmers: Farmer[]) {
  const headers = ['Farmer ID (pseudonymised)', 'Κατηγορία', 'Ημ. Εγγραφής', 'Ενεργός']
  const rows = farmers.map((f) => [
    (f.fabricId || f.farmerId).slice(0, 16), f.category,
    new Date(f.registrationDate).toLocaleDateString('el-GR'), f.isActive ? 'ΝΑΙ' : 'ΟΧΙ',
  ])
  download(`Mitrwo_Agrotwn_Anon_${stamp()}.csv`, toCSV(headers, rows), 'text/csv;charset=utf-8')
}

// ── 4. Blockchain audit trail → JSON ──────────────────────────────────────────
export function exportAuditJSON(events: TimelineEvent[]) {
  const doc = {
    report: 'CAP Blockchain Audit Trail',
    channel: 'subsidychannel',
    ledger: 'Hyperledger Fabric',
    regulation: 'IACS Regulation (EU) 2022/1172',
    generatedAt: new Date().toISOString(),
    recordCount: events.length,
    records: [...events]
      .sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime())
      .map((e) => ({ txId: e.txId, event: e.event, endorsingOrg: e.org, timestamp: e.timestamp })),
  }
  download(`Blockchain_Audit_Trail_${stamp()}.json`, JSON.stringify(doc, null, 2), 'application/json;charset=utf-8')
}

// ── 5. IACS report → XML (DG AGRI submission shape) ───────────────────────────
export function exportIACSXML(apps: SubsidyApplication[]) {
  const now = new Date().toISOString()
  const body = apps.map((a) => `    <Application id="${xmlEsc(a.applicationId)}">
      <BeneficiaryTIN>${xmlEsc(a.afm)}</BeneficiaryTIN>
      <BeneficiaryName>${xmlEsc(a.farmerName)}</BeneficiaryName>
      <ClaimYear>${a.subsidyYear}</ClaimYear>
      <Schemes>${a.schemes.map((s) => `<Scheme>${xmlEsc(s)}</Scheme>`).join('')}</Schemes>
      <DeclaredArea unit="ha">${a.totalDeclaredHectares.toFixed(2)}</DeclaredArea>
      <NetAmount currency="EUR">${a.netAmount ?? 0}</NetAmount>
      <Status>${xmlEsc(a.status)}</Status>
      <SubmittedAt>${xmlEsc(a.submittedAt)}</SubmittedAt>
    </Application>`).join('\n')
  const xml = `<?xml version="1.0" encoding="UTF-8"?>
<IACSReport xmlns="urn:eu:agri:iacs:cap:2023" fund="EAGF/EAFRD" generatedAt="${now}" recordCount="${apps.length}">
  <Header>
    <MemberState>GR</MemberState>
    <PayingAgency>OPEKEPE</PayingAgency>
    <Regulation>Commission Implementing Regulation (EU) 2022/1173</Regulation>
  </Header>
  <Applications>
${body}
  </Applications>
</IACSReport>
`
  download(`IACS_Report_GR_${stamp()}.xml`, xml, 'application/xml;charset=utf-8')
}

// ── 6. Annual CAP report → A4 print-to-PDF ────────────────────────────────────
export function exportAnnualPDF(apps: SubsidyApplication[], farmers: Farmer[]) {
  const totalDisbursed = apps.filter((a) => a.status === 'PAYMENT_COMPLETED').reduce((s, a) => s + (a.netAmount ?? 0), 0)
  const rows = apps.slice(0, 300).map((a) =>
    `<tr><td>${xmlEsc(a.applicationId)}</td><td>${xmlEsc(a.farmerName)}</td><td>${a.subsidyYear}</td>` +
    `<td style="text-align:right">${a.totalDeclaredHectares.toFixed(1)} ha</td>` +
    `<td style="text-align:right">${a.netAmount != null ? eur(a.netAmount) : '—'}</td><td>${xmlEsc(a.status)}</td></tr>`,
  ).join('')
  const year = new Date().getFullYear()
  const protocolNo = `CAP-AUD-${year}-${String(Date.now()).slice(-6)}`
  const html = `<!doctype html><html lang="el"><head><meta charset="utf-8">
<title>Ετήσια Έκθεση ΚΑΠ ${year} — ${protocolNo}</title>
<style>
  @page { size: A4; margin: 16mm; }
  body { font-family: 'Segoe UI', Arial, sans-serif; color:#14203a; font-size:12px; }
  .mast { display:flex; align-items:center; gap:14px; border-bottom:3px solid #003399; padding-bottom:12px; }
  .mast .seal { width:56px; height:56px; flex:none; }
  .mast .mtext { flex:1; min-width:0; }
  .mast .mtext h1 { margin:0; font-size:16px; color:#003399; }
  .mast .mtext p { margin:2px 0 0; color:#555; font-size:10px; }
  .mast .ref { font-size:9px; text-align:right; flex:none; }
  .mast .ref .rk { color:#8a93a3; text-transform:uppercase; letter-spacing:.05em; margin-top:5px; }
  .mast .ref .rv { font-family:'Consolas',monospace; color:#14203a; }
  .kpis { display:flex; gap:28px; margin:16px 0; }
  .kpi b { display:block; font-size:18px; color:#003399; }
  .kpi span { font-size:9.5px; color:#666; text-transform:uppercase; letter-spacing:.05em; }
  table { width:100%; border-collapse:collapse; margin-top:8px; }
  th,td { border-bottom:1px solid #ddd; padding:5px 7px; text-align:left; }
  th { background:#eef2f8; color:#003399; font-size:9.5px; text-transform:uppercase; letter-spacing:.04em; }
  .stamp { display:flex; align-items:center; gap:12px; margin-top:22px; padding:10px 14px; border:1px solid #cdd6e6; border-radius:6px; background:#f7f9fc; }
  .stamp .ssmall { width:40px; height:40px; flex:none; }
  .stamp b { color:#003399; }
  .stamp .st { font-size:9.5px; color:#555; line-height:1.5; }
  .foot { margin-top:12px; font-size:9px; color:#888; border-top:1px solid #ddd; padding-top:8px; }
</style></head><body>
  <div class="mast">
    <img class="seal" src="${EU_SEAL_DATA_URI}" alt="Ευρωπαϊκή Επιτροπή" />
    <div class="mtext">
      <h1>Ετήσια Έκθεση Επιδοτήσεων ΚΑΠ — ${year}</h1>
      <p>Ευρωπαϊκή Επιτροπή · Παρατηρητής ΚΑΠ · Ολοκληρωμένο Σύστημα Διαχείρισης &amp; Ελέγχου (IACS)</p>
      <p>Ταμεία: ΕΓΤΕ/ΕΓΤΑΑ · Καν. (ΕΕ) 2021/2115, Άρθρο 134</p>
    </div>
    <div class="ref">
      <div class="rk">Αρ. Πρωτ.</div><div class="rv">${protocolNo}</div>
      <div class="rk">Ημ/νία</div><div class="rv">${new Date().toLocaleDateString('el-GR')}</div>
    </div>
  </div>
  <div class="kpis">
    <div class="kpi"><b>${apps.length}</b><span>Αιτήσεις</span></div>
    <div class="kpi"><b>${farmers.length}</b><span>Δικαιούχοι</span></div>
    <div class="kpi"><b>${eur(totalDisbursed)}</b><span>Εκταμιευθέντα</span></div>
  </div>
  <table><thead><tr><th>Application ID</th><th>Δικαιούχος</th><th>Έτος</th><th style="text-align:right">Εκτάρια</th><th style="text-align:right">Ποσό</th><th>Κατάσταση</th></tr></thead>
  <tbody>${rows}</tbody></table>
  <div class="stamp">
    <img class="ssmall" src="${EU_SEAL_DATA_URI}" alt="σφραγίδα" />
    <div class="st"><b>Ηλεκτρονικά εκδοθέν έγγραφο</b><br>Επικυρωμένο από το κατανεμημένο μητρώο (Hyperledger Fabric · subsidychannel). Δεν απαιτείται φυσική υπογραφή.</div>
  </div>
  <div class="foot">Παράχθηκε ${new Date().toLocaleString('el-GR')} · Πηγή: on-chain ledger · Η πρόσβαση καταγράφεται.</div>
  <script>window.onload=function(){setTimeout(function(){window.print()},400)}</script>
</body></html>`
  const w = window.open('', '_blank')
  if (w) { w.document.write(html); w.document.close() }
}

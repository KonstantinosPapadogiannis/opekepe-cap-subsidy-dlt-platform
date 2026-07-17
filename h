[1mdiff --git a/backends/internal/oauth/oauth.go b/backends/internal/oauth/oauth.go[m
[1mindex 34d7239..dfcd876 100644[m
[1m--- a/backends/internal/oauth/oauth.go[m
[1m+++ b/backends/internal/oauth/oauth.go[m
[36m@@ -522,24 +522,72 @@[m [mfunc htmlEscape(s string) string {[m
 	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)[m
 }[m
 [m
[31m-const taxisnetPageCSS = `body{font-family:system-ui,sans-serif;background:#f0f4f8;margin:0;padding:2rem}[m
[31m-.card{max-width:420px;margin:0 auto;background:#fff;border-radius:8px;box-shadow:0 2px 8px #0002;padding:2rem}[m
[31m-h1{color:#003375;font-size:1.25rem;margin:0 0 .5rem}[m
[31m-.sub{color:#666;font-size:.85rem;margin-bottom:1.5rem}[m
[31m-label{display:block;font-size:.85rem;margin:.75rem 0 .25rem;color:#333}[m
[31m-input{width:100%;padding:.6rem;border:1px solid #ccc;border-radius:4px;box-sizing:border-box}[m
[31m-button{width:100%;margin-top:1.25rem;padding:.75rem;background:#003375;color:#fff;border:none;border-radius:4px;font-size:1rem;cursor:pointer}[m
[31m-.badge{background:#e8f0fe;color:#003375;padding:.25rem .5rem;border-radius:4px;font-size:.75rem}[m
[31m-.err{background:#fdecea;color:#b3261e;padding:.6rem .75rem;border-radius:4px;font-size:.85rem;margin:0 0 1rem}[m
[31m-.ok{background:#e6f4ea;color:#137333;padding:.6rem .75rem;border-radius:4px;font-size:.85rem;margin:0 0 1rem}[m
[31m-.alt{margin-top:1rem;text-align:center;font-size:.85rem}[m
[31m-.alt a{color:#003375}`[m
[32m+[m[32mconst taxisnetPageCSS = `:root{color-scheme:light}[m
[32m+[m[32m*{box-sizing:border-box}[m
[32m+[m[32mbody{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;background:#eef2f7;margin:0;min-height:100vh;display:flex;flex-direction:column}[m
[32m+[m[32m.govbar{background:#003375;color:#fff;padding:.55rem 1.25rem;display:flex;flex-wrap:wrap;align-items:center;gap:.5rem;font-size:.75rem;letter-spacing:.02em}[m
[32m+[m[32m.govbar strong{font-weight:700}[m
[32m+[m[32m.govbar .sep{opacity:.45;margin:0 .1rem}[m
[32m+[m[32m.main{flex:1;display:flex;align-items:center;justify-content:center;padding:2.5rem 1.5rem}[m
[32m+[m[32m.card{width:100%;max-width:400px;background:#fff;border-radius:14px;box-shadow:0 1px 2px rgba(0,0,0,.04),0 16px 32px -12px rgba(0,51,117,.18);padding:2.5rem 2.25rem;border:1px solid #e2e8f0}[m
[32m+[m[32m.brand{display:flex;align-items:center;gap:.85rem;margin-bottom:1.5rem}[m
[32m+[m[32m.brand-text p{margin:0}[m
[32m+[m[32m.brand-text p:first-child{font-weight:800;color:#003375;font-size:1rem;letter-spacing:.02em;line-height:1.25}[m
[32m+[m[32m.brand-text p:last-child{color:#8592a6;font-size:.72rem;margin-top:.15rem}[m
[32m+[m[32m.badge{display:inline-flex;align-items:center;gap:.4rem;background:#e8f0fe;color:#003375;padding:.3rem .7rem;border-radius:999px;font-size:.7rem;font-weight:700;letter-spacing:.03em;margin-bottom:1rem}[m
[32m+[m[32mh1{color:#0f172a;font-size:1.5rem;font-weight:800;margin:0 0 .4rem;letter-spacing:-.01em}[m
[32m+[m[32m.sub{color:#64748b;font-size:.875rem;margin:0 0 1.75rem;line-height:1.5}[m
[32m+[m[32mlabel{display:block;font-size:.8rem;font-weight:600;margin:1.35rem 0 .4rem;color:#334155}[m
[32m+[m[32minput{width:100%;padding:.7rem .85rem;border:1.5px solid #cbd5e1;border-radius:8px;font-size:.95rem;color:#0f172a;background:#fff;box-sizing:border-box;transition:border-color .15s,box-shadow .15s}[m
[32m+[m[32minput:focus{outline:none;border-color:#1e40af;box-shadow:0 0 0 3px rgba(30,64,175,.15)}[m
[32m+[m[32mbutton{width:100%;margin-top:1.75rem;padding:.85rem;background:#003375;color:#fff;border:none;border-radius:8px;font-size:.95rem;font-weight:700;cursor:pointer;transition:background .15s}[m
[32m+[m[32mbutton:hover{background:#00285c}[m
[32m+[m[32mbutton:focus-visible{outline:3px solid rgba(30,64,175,.35);outline-offset:2px}[m
[32m+[m[32m.err{display:flex;gap:.5rem;align-items:flex-start;background:#fef2f2;color:#b91c1c;border:1px solid #fecaca;padding:.7rem .9rem;border-radius:8px;font-size:.85rem;margin:0 0 1.25rem;line-height:1.4}[m
[32m+[m[32m.ok{background:#f0fdf4;color:#15803d;border:1px solid #bbf7d0;padding:.7rem .9rem;border-radius:8px;font-size:.85rem;margin:0 0 1.25rem;line-height:1.4}[m
[32m+[m[32m.alt{margin-top:1.75rem;text-align:center;font-size:.85rem;color:#64748b}[m
[32m+[m[32m.alt a{color:#003375;font-weight:600;text-decoration:none}[m
[32m+[m[32m.alt a:hover{text-decoration:underline}[m
[32m+[m[32m.foot{text-align:center;font-size:.7rem;color:#94a3b8;margin-top:1.75rem}[m
[32m+[m[32m@media (max-width:480px){.card{padding:2rem 1.5rem;border-radius:10px}.govbar{font-size:.68rem}}`[m
[32m+[m
[32m+[m[32m// aadeEmblem is the ΑΑΔΕ "scales of justice" mark, kept visually identical to[m
[32m+[m[32m// the badge used across the org's React portals (OrgLogo.tsx) for brand consistency.[m
[32m+[m[32mconst aadeEmblem = `<svg width="44" height="44" viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">[m
[32m+[m[32m<rect x="2" y="2" width="60" height="60" rx="12" fill="#1565C0"/>[m
[32m+[m[32m<rect x="2" y="2" width="60" height="60" rx="12" fill="none" stroke="#42A5F5" stroke-width="1.5"/>[m
[32m+[m[32m<line x1="32" y1="14" x2="32" y2="52" stroke="#BBDEFB" stroke-width="2.5" stroke-linecap="round"/>[m
[32m+[m[32m<line x1="16" y1="22" x2="48" y2="22" stroke="#BBDEFB" stroke-width="2" stroke-linecap="round"/>[m
[32m+[m[32m<line x1="16" y1="22" x2="16" y2="34" stroke="#90CAF9" stroke-width="1.5"/>[m
[32m+[m[32m<path d="M11 34 Q16 38 21 34" stroke="#90CAF9" stroke-width="1.5" fill="none"/>[m
[32m+[m[32m<line x1="48" y1="22" x2="48" y2="34" stroke="#90CAF9" stroke-width="1.5"/>[m
[32m+[m[32m<path d="M43 34 Q48 38 53 34" stroke="#90CAF9" stroke-width="1.5" fill="none"/>[m
[32m+[m[32m<path d="M26 50 L38 50" stroke="#BBDEFB" stroke-width="2" stroke-linecap="round"/>[m
[32m+[m[32m<rect x="5" y="5" width="54" height="3" rx="1.5" fill="#1976D2"/>[m
[32m+[m[32m<rect x="5" y="56" width="54" height="3" rx="1.5" fill="#1976D2"/>[m
[32m+[m[32m</svg>`[m
[32m+[m
[32m+[m[32m// greekFlag is a small inline rendition of the national flag used in the[m
[32m+[m[32m// gov.gr-style top bar shown on every Greek public-sector portal.[m
[32m+[m[32mconst greekFlag = `<svg width="20" height="14" viewBox="0 0 27 18" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">[m
[32m+[m[32m<rect width="27" height="18" fill="#0D5EAF"/>[m
[32m+[m[32m<g fill="#fff"><rect y="2" width="27" height="2"/><rect y="6" width="27" height="2"/><rect y="10" width="27" height="2"/><rect y="14" width="27" height="2"/></g>[m
[32m+[m[32m<rect width="10" height="10" fill="#0D5EAF"/>[m
[32m+[m[32m<rect x="4" width="2" height="10" fill="#fff"/>[m
[32m+[m[32m<rect y="4" width="10" height="2" fill="#fff"/>[m
[32m+[m[32m</svg>`[m
[32m+[m
[32m+[m[32mconst taxisnetGovbar = `<div class="govbar">` + greekFlag + `[m
[32m+[m[32m<strong>ΕΛΛΗΝΙΚΗ ΔΗΜΟΚΡΑΤΙΑ</strong><span class="sep">·</span><span>Ανεξάρτητη Αρχή Δημοσίων Εσόδων</span>[m
[32m+[m[32m</div>`[m
 [m
 const taxisnetLoginHTML = `<!DOCTYPE html>[m
[31m-<html lang="el"><head><meta charset="utf-8"><title>Σύνδεση Taxisnet</title>[m
[32m+[m[32m<html lang="el"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Σύνδεση Taxisnet</title>[m
 <style>` + taxisnetPageCSS + `</style></head><body>[m
[31m-<div class="card">[m
[31m-<p class="badge">ΑΑΔΕ · Taxisnet</p>[m
[32m+[m[32m` + taxisnetGovbar + `[m
[32m+[m[32m<main class="main"><div class="card">[m
[32m+[m[32m<div class="brand">` + aadeEmblem + `<div class="brand-text"><p>Α.Α.Δ.Ε.</p><p>Ανεξάρτητη Αρχή Δημοσίων Εσόδων</p></div></div>[m
[32m+[m[32m<p class="badge">TAXISnet · Ταυτοποίηση</p>[m
 <h1>Σύνδεση πολίτη</h1>[m
 <p class="sub">Ταυτοποίηση για πρόσβαση στην πύλη ΟΠΕΚΕΠΕ</p>[m
 {{notice}}[m
[36m@@ -550,18 +598,20 @@[m [mconst taxisnetLoginHTML = `<!DOCTYPE html>[m
 <input type="hidden" name="code_challenge" value="{{code_challenge}}">[m
 <input type="hidden" name="code_challenge_method" value="{{code_challenge_method}}">[m
 <input type="hidden" name="csrf_token" value="{{csrf_token}}">[m
[31m-<label>ΑΦΜ</label><input name="afm" required pattern="[0-9]+" inputmode="numeric" autocomplete="username">[m
[31m-<label>Κωδικός Taxisnet</label><input name="password" type="password" required autocomplete="current-password">[m
[32m+[m[32m<label for="afm">ΑΦΜ</label><input id="afm" name="afm" required pattern="[0-9]+" inputmode="numeric" autocomplete="username">[m
[32m+[m[32m<label for="password">Κωδικός Taxisnet</label><input id="password" name="password" type="password" required autocomplete="current-password">[m
 <button type="submit">Σύνδεση</button>[m
 </form>[m
[31m-<p class="alt">Πρώτη φορά; <a href="/oauth/activate?client_id={{client_id}}&amp;redirect_uri={{redirect_uri}}&amp;state={{state}}&amp;code_challenge={{code_challenge}}&amp;code_challenge_method={{code_challenge_method}}">Ενεργοποίηση λογαριασμού</a></p>[m
[31m-</div></body></html>`[m
[32m+[m[32m<p class="foot">© 2026 Α.Α.Δ.Ε. — Επίσημη πύλη Taxisnet</p>[m
[32m+[m[32m</div></main></body></html>`[m
 [m
 const taxisnetActivateHTML = `<!DOCTYPE html>[m
[31m-<html lang="el"><head><meta charset="utf-8"><title>Ενεργοποίηση Taxisnet</title>[m
[32m+[m[32m<html lang="el"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Ενεργοποίηση Taxisnet</title>[m
 <style>` + taxisnetPageCSS + `</style></head><body>[m
[31m-<div class="card">[m
[31m-<p class="badge">ΑΑΔΕ · Taxisnet</p>[m
[32m+[m[32m` + taxisnetGovbar + `[m
[32m+[m[32m<main class="main"><div class="card">[m
[32m+[m[32m<div class="brand">` + aadeEmblem + `<div class="brand-text"><p>Α.Α.Δ.Ε.</p><p>Ανεξάρτητη Αρχή Δημοσίων Εσόδων</p></div></div>[m
[32m+[m[32m<p class="badge">TAXISnet · Ενεργοποίηση</p>[m
 <h1>Ενεργοποίηση λογαριασμού</h1>[m
 <p class="sub">Ορίστε τον προσωπικό σας κωδικό. Το ΑΦΜ πρέπει να υπάρχει στο φορολογικό μητρώο.</p>[m
 {{notice}}[m
[36m@@ -572,12 +622,13 @@[m [mconst taxisnetActivateHTML = `<!DOCTYPE html>[m
 <input type="hidden" name="code_challenge" value="{{code_challenge}}">[m
 <input type="hidden" name="code_challenge_method" value="{{code_challenge_method}}">[m
 <input type="hidden" name="csrf_token" value="{{csrf_token}}">[m
[31m-<label>ΑΦΜ</label><input name="afm" required pattern="[0-9]+" inputmode="numeric" autocomplete="username">[m
[31m-<label>Ονοματεπώνυμο (προαιρετικό)</label><input name="full_name" autocomplete="name">[m
[31m-<label>Email (προαιρετικό)</label><input name="email" type="email" autocomplete="email">[m
[31m-<label>Νέος κωδικός (τουλάχιστον 8 χαρακτήρες)</label><input name="password" type="password" required minlength="8" autocomplete="new-password">[m
[31m-<label>Επιβεβαίωση κωδικού</label><input name="password_confirm" type="password" required minlength="8" autocomplete="new-password">[m
[32m+[m[32m<label for="afm">ΑΦΜ</label><input id="afm" name="afm" required pattern="[0-9]+" inputmode="numeric" autocomplete="username">[m
[32m+[m[32m<label for="full_name">Ονοματεπώνυμο (προαιρετικό)</label><input id="full_name" name="full_name" autocomplete="name">[m
[32m+[m[32m<label for="email">Email (προαιρετικό)</label><input id="email" name="email" type="email" autocomplete="email">[m
[32m+[m[32m<label for="password">Νέος κωδικός (τουλάχιστον 8 χαρακτήρες)</label><input id="password" name="password" type="password" required minlength="8" autocomplete="new-password">[m
[32m+[m[32m<label for="password_confirm">Επιβεβαίωση κωδικού</label><input id="password_confirm" name="password_confirm" type="password" required minlength="8" autocomplete="new-password">[m
 <button type="submit">Ενεργοποίηση</button>[m
 </form>[m
 <p class="alt">Έχετε ήδη κωδικό; <a href="/oauth/authorize?response_type=code&amp;client_id={{client_id}}&amp;redirect_uri={{redirect_uri}}&amp;state={{state}}&amp;code_challenge={{code_challenge}}&amp;code_challenge_method={{code_challenge_method}}">Σύνδεση</a></p>[m
[31m-</div></body></html>`[m
[32m+[m[32m<p class="foot">© 2026 Α.Α.Δ.Ε. — Επίσημη πύλη Taxisnet</p>[m
[32m+[m[32m</div></main></body></html>`[m

SHELL := /usr/bin/env bash
ROOT  := $(shell cd .. && pwd)

# Το Go tarball εγκαθιστά σε /usr/local/go/bin και ΚΑΝΕΝΑ distro δεν το βάζει στο
# PATH ενός non-login shell — δηλαδή ακριβώς του shell που ανοίγει το make. Χωρίς
# αυτή τη γραμμή το `make test-unit` πέφτει με «go: command not found» σε ένα
# μηχάνημα όπου το `go version` δουλεύει μια χαρά στο τερματικό.
export PATH := $(PATH):/usr/local/go/bin:$(HOME)/go/bin

.PHONY: test-unit test-static test-security test-smoke test-integration test-e2e test-e2e-wallet test-regression test-pentest test-farmer-session test-all test-full-down

# ── δεν χρειάζονται το stack πάνω ──────────────────────────────────────────
#
# ΕΝΑ test ανά module, ΜΕΣΑ στο module. Τα Go unit tests ζούσαν σε δύο δικά τους
# modules κάτω από tests/unit/, καθένα με go.mod και `replace` προς τον κώδικα
# που τεστάρει. Το κόστος δεν ήταν η αταξία: ήταν ότι το `cd chaincodes && go
# test ./...` — η εντολή που θα έτρεχε οποιοσδήποτε, και που τρέχει κάθε CI —
# ανέφερε ΕΠΙΤΥΧΙΑ έχοντας τρέξει ΜΗΔΕΝ tests. 122 tests συμβολαίων ήταν
# αόρατα σε όποιον δεν ήξερε το δεύτερο μονοπάτι.
test-unit:
	cd "$(ROOT)/chaincodes" && GOWORK=off go test ./...
	cd "$(ROOT)/external"   && GOWORK=off go test ./...
	cd "$(ROOT)/backends"   && GOWORK=off go test ./...
	npx vitest run unit/frontend

# Πραγματικά, δουλεύοντα headed-Chromium e2e (lock-flow + sign-flow) — δεν
# μπαίνουν στο test-e2e/test-all γιατί οι επεκτάσεις browser δεν τρέχουν
# headless (Playwright/Chrome constraint), άρα δεν είναι CI-friendly· τρέχονται
# ρητά, χειροκίνητα. Δεν χρειάζονται το stack (BUILD_CSR/STORE_CERT/SIGN_FABRIC
# είναι καθαρό τοπικό crypto/storage, βλ. σχόλια στα ίδια τα .e2e.ts).
test-e2e-wallet:
	npm run test:e2e:wallet

test-static:
	./static-analysis/run.sh

test-security:
	./security/dependency-scan.sh
	./security/gosec.sh
	./security/container-scan.sh
	./security/secrets-scan.sh

# ── χρειάζονται το stack πάνω (reuse-if-running, βλ. harness/stack.sh) ────
test-smoke:
	./harness/stack.sh up
	./smoke/smoke_test.sh

test-integration:
	./harness/stack.sh up
	cd integration && go test ./... -v

test-e2e:
	./harness/stack.sh up
	cd e2e && npx playwright test

test-regression:
	./harness/stack.sh up
	npx vitest run regression

# Ζωντανά penetration probes (auth bypass, injection, OAuth/PKCE, infra
# exposure) πάνω στο τρέχον stack· δεν μπαίνει στο test-all γιατί είναι
# audit ενέργεια που τρέχεται ρητά/χειροκίνητα, όχι τμήμα του regular CI loop.
test-pentest:
	./harness/stack.sh up
	./security/pentest.sh
	./security/farmer-session.sh

# Η ΝΟΜΙΜΗ διαδρομή του αγρότη (enroll → challenge → υπογραφή → session → τα
# δικά του δεδομένα). Ξεχωριστό target επειδή, σε αντίθεση με το pentest.sh, ΔΕΝ
# είναι read-only: καταχωρεί και ανακαλεί μια πεταμένη ταυτότητα στο FarmersMSP CA.
test-farmer-session:
	./harness/stack.sh up
	./security/farmer-session.sh

test-all: test-unit test-static test-security test-smoke test-integration test-e2e test-regression

# Ρητό teardown — ΠΟΤΕ δεν καλείται αυτόματα από τα παραπάνω targets.
test-full-down:
	./harness/stack.sh down

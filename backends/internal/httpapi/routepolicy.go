package httpapi

import "strings"

// Route policy — WHO may call WHAT, stated once, explicitly.
//
// ── ΤΟ ΠΡΟΒΛΗΜΑ ΠΟΥ ΛΥΝΕΙ ────────────────────────────────────────────────────
//
// Authentication used to be decided by a list of exempt PREFIXES:
//
//	if path == "/health" || strings.HasPrefix(path, "/api/farmer/") ||
//	   strings.HasPrefix(path, "/oauth/") || strings.HasPrefix(path, "/api/internal/") { … }
//
// Three things are wrong with that shape, and none of them are style:
//
//  1. A prefix exemption is PERMANENT AND UNBOUNDED. `/api/internal/` was opened
//     for one lookup; from then on, anything any developer ever mounts under that
//     prefix is unauthenticated, forever, without anyone deciding it. The
//     exemption outlives the reason for it.
//  2. The DEFAULT IS OPEN for anything that matches. A new route inherits the
//     policy of its neighbours by accident of naming.
//  3. It answers "is a token required?" but never "who is this caller supposed to
//     be?" — so a route reachable by a citizen and a route reachable by an
//     unauthenticated script look identical in the code.
//
// Here every route is classified explicitly, the classes say WHO rather than
// whether, and an UNRECOGNISED PATH IS DENIED. Adding a route now means deciding
// its audience; forgetting to decide fails closed instead of open.

// Audience is who a route is for.
type Audience int

const (
	// AudUnknown — not in the table. Denied. This is the default, on purpose:
	// the safe direction for a mistake is "nobody can reach it yet".
	AudUnknown Audience = iota

	// AudProbe — liveness/readiness. No identity, no data: whether the process is
	// up, whether its dependencies answer, whether the channel responds. A docker
	// healthcheck cannot hold a credential, so requiring one here would make a
	// healthy service permanently report itself unhealthy.
	AudProbe

	// AudCitizen — a citizen's browser, authenticated by the Taxisnet OAuth flow
	// (PKCE + exact redirect allowlist), NOT by staff SSO. These routes are
	// deliberately outside Keycloak: a farmer has no staff account and never will.
	AudCitizen

	// AudFarmer — a farmer acting on THEIR OWN records. Authenticated by the key
	// only they hold (FarmersMSP), and — since the ownership check landed — bound
	// to a specific ΑΦΜ, so one farmer cannot read another's file.
	AudFarmer

	// AudStaff — an employee of THIS organisation, with a Keycloak token from this
	// org's own realm. Per-route role checks (RequireActor) sit on top.
	AudStaff
)

func (a Audience) String() string {
	switch a {
	case AudProbe:
		return "probe"
	case AudCitizen:
		return "citizen"
	case AudFarmer:
		return "farmer"
	case AudStaff:
		return "staff"
	default:
		return "unknown"
	}
}

// routeRule maps a path (exact, or a subtree when Prefix) to its audience.
type routeRule struct {
	Path     string
	Prefix   bool
	Audience Audience
}

// routeTable is the complete, ordered policy. First match wins, so the specific
// entries above a subtree can carve exceptions out of it — which is how a single
// staff route can live inside an otherwise citizen-facing prefix.
//
// Anything absent is AudUnknown and therefore denied.
var routeTable = []routeRule{
	// ── probes ────────────────────────────────────────────────────────────────
	{Path: "/health", Audience: AudProbe},
	{Path: "/ready", Audience: AudProbe},
	{Path: "/ready/chain", Audience: AudProbe},

	// ── the citizen identity provider (ΑΑΔΕ only) ─────────────────────────────
	// Reached by a citizen's BROWSER through the connector's proxy. Its security
	// is the OAuth flow's own; a bearer token the browser does not have would
	// break every login.
	{Path: "/oauth/", Prefix: true, Audience: AudCitizen},

	// ── farmer self-service ───────────────────────────────────────────────────
	// The staff-facing review queue lives under a DIFFERENT prefix
	// (/api/admin/registration-requests), so nothing here needs carving out.
	{Path: "/api/farmer/", Prefix: true, Audience: AudFarmer},

	// ── staff ─────────────────────────────────────────────────────────────────
	{Path: "/api/", Prefix: true, Audience: AudStaff},
}

// audienceFor classifies a request path. Unrecognised ⇒ AudUnknown ⇒ denied.
func audienceFor(path string) Audience {
	for _, r := range routeTable {
		if r.Prefix {
			if strings.HasPrefix(path, r.Path) {
				return r.Audience
			}
			continue
		}
		if path == r.Path {
			return r.Audience
		}
	}
	return AudUnknown
}

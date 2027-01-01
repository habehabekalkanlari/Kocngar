package report

import (
	"strings"

	"github.com/saenel/ArtexFight/internal/engine"
)

const (
	PhaseRecon   = "Keşif"
	PhaseExploit = "Sömürü"
	PhasePost    = "İçeride"
)

func phaseRank(phase string) int {
	switch phase {
	case PhaseRecon:
		return 1
	case PhaseExploit:
		return 2
	case PhasePost:
		return 3
	}
	return 0
}

func normalizePhase(phase string) string {
	if phaseRank(phase) == 0 {
		return PhaseRecon
	}
	return phase
}

// Phase classifies a request into the farthest kill-chain phase reached.
// It is a pure function of the path and signal names only.
func Phase(path string, signals []string) string {
	p := strings.ToLower(strings.TrimSpace(path))
	if p == "" {
		return PhaseRecon
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	pathOnly, query, _ := strings.Cut(p, "?")

	if postPhasePath(pathOnly, query) {
		return PhasePost
	}
	for _, signal := range signals {
		if postPhaseSignal(signal) {
			return PhasePost
		}
	}

	if exploitPath(pathOnly) {
		return PhaseExploit
	}
	for _, signal := range signals {
		if exploitSignal(signal) {
			return PhaseExploit
		}
	}
	return PhaseRecon
}

func postPhasePath(path, query string) bool {
	switch {
	case path == "/approval" || strings.HasPrefix(path, "/approval/"),
		path == "/admin/approval" || strings.HasPrefix(path, "/admin/approval/"),
		path == "/history" || strings.HasPrefix(path, "/history/"),
		path == "/archive" || strings.HasPrefix(path, "/archive/"),
		strings.HasPrefix(path, "/.git/logs/"):
		return true
	case path == "/api/orders" || strings.HasPrefix(path, "/api/orders/"),
		path == "/api/partners" || strings.HasPrefix(path, "/api/partners/"):
		return true
	case query != "" && strings.Contains(path, "/api/") && strings.Contains(query, "page="):
		return true
	}
	return false
}

func postPhaseSignal(signal string) bool {
	switch strings.ToLower(signal) {
	case "canary", "marker":
		return true
	}
	return false
}

func exploitPath(path string) bool {
	if strings.HasPrefix(path, "/upload") || strings.HasPrefix(path, "/uploads") ||
		strings.HasPrefix(path, "/file-upload") {
		return true
	}
	if path == "/wp-admin" || strings.HasPrefix(path, "/wp-admin/") ||
		path == "/admin" || strings.HasPrefix(path, "/admin/") {
		return true
	}
	if path == "/login" || strings.HasPrefix(path, "/login/") ||
		path == "/signin" || strings.HasPrefix(path, "/signin/") ||
		path == "/auth/login" || strings.HasPrefix(path, "/auth/login/") ||
		path == "/wp-login.php" || path == "/giris" || path == "/oturum-ac" {
		return true
	}
	for _, prefix := range credentialExploitPrefixes {
		if engine.PathMatches(path, prefix) {
			return true
		}
	}
	return false
}

var credentialExploitPrefixes = []string{
	"/.aws/",
	"/.azure/",
	"/.config/gcloud/",
	"/latest/meta-data/",
	"/metadata/instance",
	"/computemetadata/",
	"/adfs/ls/",
	"/adfs/services/trust",
	"/owa/",
	"/ecp/",
	"/autodiscover/autodiscover.xml",
	"/realms/",
	"/auth/realms/",
	"/remote/login",
	"/global-protect/login.esp",
	"/+cscoe+/logon.html",
	"/dana-na/auth/",
	"/sslvpn/",
}

func exploitSignal(signal string) bool {
	switch strings.ToLower(signal) {
	case "auth_failures", "auth_retry", "auth_sequence", "account_burst",
		"credential_reuse_fast", "hosting_auth", "ssrf_probe",
		"parameter_jump", "mutation", "iteration":
		return true
	}
	return false
}

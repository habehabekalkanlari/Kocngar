package report

import (
	"strings"
	"testing"
)

func TestBrandedReportTitle(t *testing.T) {
	var out strings.Builder
	Describe(&out, Summary{Campaigns: map[string]*Totals{}}, nil)
	if !strings.HasPrefix(out.String(), "Koçngar | last 7 days | Campaigns: 0\n") {
		t.Fatalf("unexpected report title: %q", out.String())
	}
}

func TestBrandedResourceAlert(t *testing.T) {
	got := string(notification{resource: true}.payload())
	if !strings.Contains(got, "Check Koçngar logs and dashboard.") {
		t.Fatalf("unexpected resource alert: %s", got)
	}
}

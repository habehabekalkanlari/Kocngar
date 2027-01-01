package report

import (
	"strings"
	"testing"
)

func TestBrandedReportTitle(t *testing.T) {
	var out strings.Builder
	Describe(&out, Summary{Campaigns: map[string]*Totals{}}, nil)
	if !strings.HasPrefix(out.String(), "Koçngar | son 7 gün | Kampanyalar: 0\n") {
		t.Fatalf("unexpected report title: %q", out.String())
	}
	if !strings.Contains(out.String(), "Saptırma veya kanarya isabeti olan kampanya kaydedilmedi.") {
		t.Fatalf("unexpected empty report body: %q", out.String())
	}
}

func TestBrandedResourceAlert(t *testing.T) {
	got := string(notification{resource: true}.payload())
	if !strings.Contains(got, "Depolama veya kapasite düşük. Koçngar günlüklerini ve panosunu kontrol edin.") {
		t.Fatalf("unexpected resource alert: %s", got)
	}
}

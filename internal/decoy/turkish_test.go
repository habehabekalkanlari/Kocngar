package decoy

import (
	"encoding/json"
	"strings"
	"testing"
)

func hasTurkishRune(s string) bool {
	for _, r := range s {
		if strings.ContainsRune("çğıöşüÇĞİÖŞÜ", r) {
			return true
		}
	}
	return false
}

func TestTurkishAdminHTML(t *testing.T) {
	v := view("/admin", 6)
	r := Render(testKey, v)
	if r.Code != 200 || r.Type != "text/html" {
		t.Fatalf("unexpected admin response: %+v", r)
	}
	for _, want := range []string{
		`<html lang="tr">`, `</html>`, "Operasyonlar", "Onay kuyruğu (",
		"Dağıtım geçmişi", "Hazırlık", "Anlık görüntü", "dağıtılıyor",
	} {
		if !strings.Contains(r.Body, want) {
			t.Fatalf("admin page missing %q: %s", want, r.Body)
		}
	}
	for _, old := range []string{
		"Operations", "Approval queue", "Deployment history", "Snapshot",
		">Staging<", "deploying", "awaiting approval",
	} {
		if strings.Contains(r.Body, old) {
			t.Fatalf("admin page still contains %q: %s", old, r.Body)
		}
	}
	v.Step = 8
	if !strings.Contains(Render(testKey, v).Body, "onay bekliyor") {
		t.Fatal("awaiting approval was not translated")
	}

	v = view("/approval", 6)
	v.Post = true
	r = Render(testKey, v)
	if r.Code != 403 || !strings.Contains(r.Body, "onay bekliyor") || strings.Contains(r.Body, "approval pending") {
		t.Fatalf("approval response not translated: %+v", r)
	}
}

func TestTurkishStatusAndNotes(t *testing.T) {
	v := view("/api/orders", 6)
	v.Fiction = "not"
	data := document(t, v)
	deployment := data["deployment"].(object)
	status, _ := deployment["status"].(string)
	if !strings.HasPrefix(status, "dağıtılıyor — not") {
		t.Fatalf("deployment status not translated with note: %q", status)
	}
	rows := data["records"].([]any)
	if rowStatus := rows[0].(object)["Status"]; rowStatus != "bekliyor" {
		t.Fatalf("record status not translated: %v", rowStatus)
	}

	v = view("/history", 12)
	v.Source = "other"
	data = document(t, v)
	if got := data["deployment"].(object)["status"]; !strings.HasPrefix(got.(string), "inceleme gerekli") {
		t.Fatalf("review status not translated: %v", got)
	}
	history := data["changes"].([]any)
	if active := history[1].(object)["status"]; active != "etkin" {
		t.Fatalf("history status not translated: %v", active)
	}

	v = view("/approval", 6)
	data = document(t, v)
	if got := data["status"]; !strings.HasPrefix(got.(string), "onay bekliyor") {
		t.Fatalf("pending approval status not translated: %v", got)
	}
}

func TestTurkishProfileDisplayNames(t *testing.T) {
	key := []byte("turkish-profile")
	var v View
	v.ID, v.Step, v.Route = strings.Repeat("a", 24), 1, "api"
	readRow := func(profile, collection string) object {
		t.Helper()
		v.Profile = profile
		r, ok := profileResponse(key, v)
		if !ok {
			t.Fatalf("no %s profile response", profile)
		}
		var data object
		if err := json.Unmarshal([]byte(r.Body), &data); err != nil {
			t.Fatal(err)
		}
		return data[collection].([]any)[0].(object)
	}
	if title := readRow("wordpress", "posts")["title"].(object)["rendered"].(string); !strings.HasPrefix(title, "Güncelleme ") {
		t.Fatalf("wordpress display name not translated: %q", title)
	}
	if label := readRow("custom", "records")["label"].(string); !strings.HasPrefix(label, "Kayıt ") {
		t.Fatalf("custom display name not translated: %q", label)
	}
	first := readRow("enterprise", "employees")["email"].(string)
	v.Profile = "enterprise"
	again, _ := profileResponse(key, v)
	var second object
	_ = json.Unmarshal([]byte(again.Body), &second)
	if first != second["employees"].([]any)[0].(object)["email"].(string) {
		t.Fatal("profile person name is not deterministic")
	}
	if !hasTurkishRune(first) {
		t.Fatalf("profile person name has no Turkish characters: %q", first)
	}

	v.Profile, v.Twin = "", "collection"
	r := Render(key, v)
	var twin object
	if err := json.Unmarshal([]byte(r.Body), &twin); err != nil {
		t.Fatal(err)
	}
	if label := twin["items"].([]any)[0].(object)["label"].(string); !strings.HasPrefix(label, "Girdi ") {
		t.Fatalf("twin display name not translated: %q", label)
	}
}

func TestTurkishCompanyAndPersonNames(t *testing.T) {
	v := view("/api/orders", 6)
	data := document(t, v)
	service := data["service"].(string)
	if !hasTurkishRune(service) {
		t.Fatalf("service name has no Turkish characters: %q", service)
	}
	if again := document(t, view("/api/orders", 6))["service"].(string); again != service {
		t.Fatalf("service name changed between renders: %q != %q", service, again)
	}
	rows := data["records"].([]any)
	email := rows[0].(object)["Email"].(string)
	if !hasTurkishRune(email) || Source(testKey, email) != v.ID+"_user_0" {
		t.Fatalf("person email not Turkish or marker broken: %q", email)
	}
}

func TestTurkishShadowMessages(t *testing.T) {
	cases := []struct {
		kind      string
		step      int
		want      string
		forbidden string
	}{
		{"other", 2, "Çok fazla deneme. Daha sonra tekrar deneyin.", "Too many attempts"},
		{"auth", 1, "Ek doğrulama gerekli.", "Additional verification"},
		{"reset", 3, "Sıfırlama isteğinin süresi doldu.", "Reset request expired"},
		{"checkout", 3, "Stok rezervasyonunun süresi doldu.", "Inventory reservation"},
		{"api", 3, "Kaynak sürümü çakışması.", "Resource version conflict"},
		{"other", 3, "İstek doğrulaması başarısız.", "Request validation failed"},
	}
	for _, tc := range cases {
		v := view("/api/orders", 6)
		v.Mutation, v.Verb, v.Post, v.WriteStep = tc.kind, "POST", true, tc.step
		r := Render(testKey, v)
		if !strings.Contains(r.Body, tc.want) || strings.Contains(r.Body, tc.forbidden) {
			t.Fatalf("%s: unexpected shadow message: %s", tc.kind, r.Body)
		}
	}
}

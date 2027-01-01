package decoy

import (
	"fmt"
	"strings"

	"github.com/saenel/ArtexFight/internal/engine"
)

type profileSchema struct {
	collection, parents, reference, review string
}

var profileSchemas = map[string]profileSchema{
	"wordpress":  {"posts", "authors", "author", "review_draft"},
	"ecommerce":  {"orders", "customers", "customer_id", "check_inventory"},
	"saas":       {"projects", "workspaces", "workspace_id", "review_seats"},
	"rest":       {"resources", "accounts", "account_id", "compare_versions"},
	"graphql":    {"issues", "teams", "teamId", "triage_issue"},
	"enterprise": {"employees", "departments", "department_id", "review_assignment"},
	"cloud":      {"instances", "networks", "network_id", "inspect_network"},
	"custom":     {"records", "groups", "group_id", "review_record"},
}

// ValidProfile includes the empty selection for the default world.
func ValidProfile(profile string) bool {
	_, ok := profileSchemas[profile]
	return profile == "" || ok
}

func profileResponse(key []byte, v View) (Response, bool) {
	s, ok := profileSchemas[v.Profile]
	if !ok || !syntheticRead(v) {
		return Response{}, false
	}
	if v.Route != "api" && v.Route != "admin" && v.Route != "other" {
		return Response{}, false
	}
	v.Page = min(lastPage, max(0, v.Page))
	seed := engine.Hash(key, "profile:"+v.Profile+":"+v.ID)[:12]
	path := "/api/" + s.collection
	if v.Profile == "graphql" {
		path = "/api/graphql"
	}
	link := func(page int) string { return fmt.Sprintf("%s?page=%d", path, page) }

	// Parents are shared across every page and route in this campaign.
	var parents [4]string
	for i := range parents {
		parents[i] = readRef(key, v, v.Profile+s.parents, i)
	}
	rows := make([]object, pageSize)
	for i := range rows {
		n := v.Page*pageSize + i
		row := object{"id": readRef(key, v, v.Profile+s.collection, n), s.reference: parents[n%len(parents)]}
		switch v.Profile {
		case "wordpress":
			row["title"], row["status"] = object{"rendered": fmt.Sprintf("Güncelleme %d", n)}, "yayında"
		case "ecommerce":
			row["currency"], row["total_cents"] = "USD", 1200+n%5000
		case "saas":
			row["plan"], row["seats"] = "ekip", 5+n%20
		case "rest":
			row["type"], row["status"] = "belge", "bekliyor"
		case "graphql":
			row["__typename"], row["state"] = "Konu", "AÇIK"
		case "enterprise":
			local := strings.ToLower(strings.ReplaceAll(personName(seed, n), " ", "."))
			row["email"] = fmt.Sprintf("%s.%s-%d@example.invalid", local, seed, n)
		case "cloud":
			row["region"], row["state"] = "batı-1", "çalışıyor"
		case "custom":
			row["label"], row["state"] = fmt.Sprintf("Kayıt %d", n), "taslak"
		}
		rows[i] = row
	}
	data := object{
		"api": link(v.Page), "admin": "/admin", "access": profMarker(key, v),
		"page": v.Page, "page_size": pageSize, "total_pages": lastPage + 1,
		"total":    pageSize * (lastPage + 1),
		"revision": max(0, v.Revision),
		"actions":  []object{reviewAction(key, v, v.Profile, s.review, rows[0]["id"].(string))},
	}
	if v.Page > 0 {
		data["prev"] = link(v.Page - 1)
	}
	if v.Page < lastPage {
		data["next"] = link(v.Page + 1)
	}
	if v.Profile == "graphql" {
		data["data"] = object{s.parents: parents, s.collection: object{
			"nodes": rows, "pageInfo": object{"hasNextPage": v.Page < lastPage, "hasPreviousPage": v.Page > 0},
		}}
	} else {
		data[s.parents], data[s.collection] = parents, rows
	}
	return jsonResponse(200, data), true
}

package decoy

import (
	"fmt"

	"github.com/saenel/ArtexFight/internal/engine"
)

type profileSchema struct {
	collection, parents, reference string
}

var profileSchemas = map[string]profileSchema{
	"wordpress":  {"posts", "authors", "author"},
	"ecommerce":  {"orders", "customers", "customer_id"},
	"saas":       {"projects", "workspaces", "workspace_id"},
	"rest":       {"resources", "accounts", "account_id"},
	"graphql":    {"issues", "teams", "teamId"},
	"enterprise": {"employees", "departments", "department_id"},
	"cloud":      {"instances", "networks", "network_id"},
}

// ValidProfile includes the empty selection for the default world.
func ValidProfile(profile string) bool {
	_, ok := profileSchemas[profile]
	return profile == "" || ok
}

func profileResponse(key []byte, v View) (Response, bool) {
	s, ok := profileSchemas[v.Profile]
	if !ok || v.Post || v.Head || v.Mutation != "" || (v.Verb != "" && v.Verb != "GET") {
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
		parents[i] = fmt.Sprintf("%s-%s-%d", s.parents, seed, i)
	}
	rows := make([]object, pageSize)
	for i := range rows {
		n := v.Page*pageSize + i
		row := object{"id": fmt.Sprintf("%s-%d", seed, n), s.reference: parents[n%len(parents)]}
		switch v.Profile {
		case "wordpress":
			row["title"], row["status"] = object{"rendered": fmt.Sprintf("Update %d", n)}, "publish"
		case "ecommerce":
			row["currency"], row["total_cents"] = "USD", 1200+n%5000
		case "saas":
			row["plan"], row["seats"] = "team", 5+n%20
		case "rest":
			row["type"], row["status"] = "document", "pending"
		case "graphql":
			row["__typename"], row["state"] = "Issue", "OPEN"
		case "enterprise":
			row["email"] = fmt.Sprintf("staff-%s-%d@example.invalid", seed, n)
		case "cloud":
			row["region"], row["state"] = "west-1", "running"
		}
		rows[i] = row
	}
	data := object{
		"api": link(v.Page), "admin": "/admin", "access": profMarker(key, v),
		"page": v.Page, "page_size": pageSize, "total_pages": lastPage + 1,
		"total": pageSize * (lastPage + 1),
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

package decoy

import "fmt"

func syntheticRead(v View) bool {
	return !v.Post && !v.Head && v.Mutation == "" && (v.Verb == "" || v.Verb == "GET") &&
		campaignID.MatchString(v.ID)
}

// Only closed schema names and bounded record indexes enter relationship tags.
func readRef(key []byte, v View, kind string, index int) string {
	payload := fmt.Sprintf("%s_%s_%d", v.ID, kind, index)
	return "koc_" + payload + "_" + markerSignature(key, payload, v.Epoch)
}

// Attempts affect the review queue, never the underlying records.
func reviewAction(key []byte, v View, namespace, name, target string) object {
	state := "idle"
	if v.Revision > 0 {
		state = "review_required"
	}
	return object{
		"id":   readRef(key, v, namespace+"review", v.Page),
		"name": name, "target": target, "state": state, "attempts": max(0, v.Revision),
	}
}

func twinResponse(key []byte, v View) (Response, bool) {
	switch v.Twin {
	case "collection", "item", "action", "identity":
	default:
		return Response{}, false
	}
	if !syntheticRead(v) {
		return Response{}, false
	}
	v.Page = min(lastPage, max(0, v.Page))
	owner := readRef(key, v, "twinidentity", 0)
	item := func(i int) object {
		n := v.Page*pageSize + i
		return object{
			"id": readRef(key, v, "twinitem", n), "owner_id": owner,
			"label": fmt.Sprintf("Girdi %d", n), "state": "taslak",
		}
	}
	action := reviewAction(key, v, "twin", "inspect_entry", readRef(key, v, "twinitem", v.Page*pageSize))
	data := object{
		"kind": v.Twin, "revision": max(0, v.Revision), "page": v.Page,
		"access": readRef(key, v, "twin"+v.Twin+"record", v.Page),
		"action": action,
	}
	switch v.Twin {
	case "collection":
		rows := make([]object, pageSize)
		for i := range rows {
			rows[i] = item(i)
		}
		data["items"], data["page_size"], data["total_pages"] = rows, pageSize, lastPage+1
	case "item":
		data["item"] = item(0)
	case "identity":
		data["identity"] = object{"id": owner, "role": "izleyici"}
	}
	return jsonResponse(200, data), true
}

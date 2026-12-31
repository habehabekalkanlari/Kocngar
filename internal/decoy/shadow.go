package decoy

import (
	"strconv"

	"github.com/saenel/ArtexFight/internal/engine"
)

func shadow(key []byte, v View) Response {
	// Keep retries on one synthetic operation, even across deployment changes.
	id := engine.Hash(key, "shadow:"+v.Mutation+":"+v.Verb+":"+v.ID)
	step := min(3, max(1, v.WriteStep))
	data := object{
		"operation_id": id,
		"trace_id":     engine.Hash(key, "trace:"+id+":"+strconv.Itoa(step)),
	}
	fail := func(code int, message string) Response {
		data["status"], data["error"] = "failed", message
		return jsonResponse(code, data)
	}

	if step == 2 {
		data["status"], data["retry_after"] = "retry", 15
		data["error"] = "Too many attempts. Try again later."
		return jsonResponse(429, data)
	}
	switch v.Mutation {
	case "auth":
		return fail(403, "Additional verification required.")
	case "reset":
		if step == 3 {
			return fail(410, "Reset request expired.")
		}
	case "checkout":
		if step == 3 {
			return fail(409, "Inventory reservation expired.")
		}
	case "api":
		if step == 3 {
			return fail(409, "Resource version conflict.")
		}
	default:
		return fail(422, "Request validation failed.")
	}
	data["status"], data["retry_after"] = "pending", 5
	return jsonResponse(202, data)
}

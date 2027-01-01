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
		data["status"], data["error"] = "başarısız", message
		return jsonResponse(code, data)
	}

	if step == 2 {
		data["status"], data["retry_after"] = "yeniden dene", 15
		data["error"] = "Çok fazla deneme. Daha sonra tekrar deneyin."
		return jsonResponse(429, data)
	}
	switch v.Mutation {
	case "auth":
		return fail(403, "Ek doğrulama gerekli.")
	case "reset":
		if step == 3 {
			return fail(410, "Sıfırlama isteğinin süresi doldu.")
		}
	case "checkout":
		if step == 3 {
			return fail(409, "Stok rezervasyonunun süresi doldu.")
		}
	case "api":
		if step == 3 {
			return fail(409, "Kaynak sürümü çakışması.")
		}
	default:
		return fail(422, "İstek doğrulaması başarısız.")
	}
	data["status"], data["retry_after"] = "bekliyor", 5
	return jsonResponse(202, data)
}

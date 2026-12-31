package engine

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Track only transitions and numeric deltas, never query strings or payloads.
type workflow struct {
	last                     time.Time
	feature, path            string
	value                    int64
	retries, jumps, advances int
}

func (w *workflow) track(r *http.Request, path, ph string, status int, now time.Time, add func(string)) {
	f := feature(path)
	recent := now.Sub(w.last) < 2*time.Second
	denied := status == 401 || status == 403 || status == 404 || status == 429
	if recent && denied && r.Referer() == "" {
		if w.feature == "environment" && f == "repository" || w.feature == "repository" && f == "environment" {
			add("route_jump")
		}
		if ph == w.path {
			w.retries++
			if w.retries == 8 {
				add("burst_retry")
			}
		} else {
			w.retries = 0
		}
	} else {
		w.retries = 0
	}
	if strings.HasPrefix(path, "/api/") {
		n := path[strings.LastIndexByte(path, '/')+1:]
		if r.URL.RawQuery != "" {
			if page := r.URL.Query().Get("page"); page != "" {
				n = page
			}
		}
		v, err := strconv.ParseInt(n, 10, 48)
		if err == nil && v > 0 {
			if recent && denied && w.value > 0 && r.Referer() == "" {
				delta := v - w.value
				switch {
				case delta == 1 || delta == -1:
					w.advances++
					if w.advances%5 == 0 {
						add("denied_walk")
					}
				case delta > 10000 || delta < -10000:
					w.jumps++
					if w.jumps%3 == 0 {
						add("parameter_jump")
					}
				}
			} else {
				w.jumps, w.advances = 0, 0
			}
			w.value = v
		} else {
			w.value = 0
		}
	} else {
		w.value = 0
	}
	w.last, w.path, w.feature = now, ph, f
}

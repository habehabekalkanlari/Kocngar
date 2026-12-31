package engine

import "time"

// MemoryState stores risk as remaining decay seconds, preserving partial
// points across requests without retaining paths or request history.
type MemoryState struct {
	UpdatedUnix    int64  `json:"updated_unix"`
	RiskSeconds    uint16 `json:"risk_seconds"`
	SensitiveUntil int64  `json:"sensitive_until"`
}

const secondsPerPoint = 5 * 60

func (m *MemoryState) remaining(now time.Time) int {
	elapsed := max(0, int(now.Sub(time.Unix(m.UpdatedUnix, 0))/time.Second))
	return max(0, min(int(m.RiskSeconds), 75*secondsPerPoint)-elapsed)
}

// Carry returns 0–75 points without refreshing evidence on window resets.
func (m *MemoryState) Carry(now time.Time) int {
	return m.remaining(now) / secondsPerPoint
}

// Record credits at most one finding per request. A sensitive exposure
// needs a second non-admin exposure within two hours to earn points.
func (m *MemoryState) Record(now time.Time, signals []string, route string) {
	points := 0
	exposure := false
	for _, signal := range signals {
		switch signal {
		case "auth_failures", "walking", "iteration":
			points = 18
		case "sensitive":
			exposure = route == "repo" || route == "backup" || route == "other"
		}
	}
	if exposure {
		if m.SensitiveUntil != 0 && now.Unix() <= m.SensitiveUntil {
			points = max(points, 14)
		}
		m.SensitiveUntil = now.Add(2 * time.Hour).Unix()
	}
	if points > 0 {
		m.RiskSeconds = uint16(min(75*secondsPerPoint, m.remaining(now)+points*secondsPerPoint))
		m.UpdatedUnix = now.Unix()
	}
}

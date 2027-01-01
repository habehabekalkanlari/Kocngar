package report

import "math"

// Price assumptions live here and nowhere else. They are ballpark figures for
// a comparable hosted model, not a bill: providers, caching, batch discounts
// and retries all move the real number. Keep them in one place so a single
// edit updates every estimate.
const (
	// InputUSDPerMTok is the assumed price per million input tokens.
	InputUSDPerMTok = 3.0
	// OutputUSDPerMTok is the assumed price per million output tokens.
	OutputUSDPerMTok = 15.0
	// charsPerToken is the usual rough ratio for mixed English/Turkish text.
	charsPerToken = 4
	// outputTokensPerRequest is the assumed reasoning/response budget per call.
	outputTokensPerRequest = 220
	// nominalBodyBytes stands in for records that carry no measured size:
	// lines written before sizes were kept, responses delivered by the edge
	// in middleware mode, and empty replies. The proxy never sees those bodies.
	nominalBodyBytes = 1200
)

// Cost is a rough estimate of what the attacker's own tooling spent while
// working through a campaign. It is advisory and may be wrong.
type Cost struct {
	USD          float64 `json:",omitempty"`
	Tokens       int     `json:",omitempty"`
	InputTokens  int     `json:",omitempty"`
	OutputTokens int     `json:",omitempty"`
	SpanMS       int64   `json:",omitempty"`
	Interactions int     `json:",omitempty"`
}

// EstimateCost prices every recorded event of a campaign, diverted or not:
// each response the attacker's tooling read costs input tokens in proportion
// to its body, and each request costs a fixed output budget. It is a pure
// function of recorded events: no clock, no storage and no map iteration, so
// the same events always produce the same estimate.
func EstimateCost(events []Event) Cost {
	if len(events) == 0 {
		return Cost{}
	}
	c := Cost{Interactions: len(events), OutputTokens: len(events) * outputTokensPerRequest}
	first, last := events[0].At, events[0].At
	chars := 0
	for _, e := range events {
		if !e.At.IsZero() {
			if first.IsZero() || e.At.Before(first) {
				first = e.At
			}
			if e.At.After(last) {
				last = e.At
			}
		}
		size := e.BodySize
		if size <= 0 {
			size = nominalBodyBytes
		}
		chars += size
	}
	c.InputTokens = chars / charsPerToken
	c.Tokens = c.InputTokens + c.OutputTokens
	if !first.IsZero() && last.After(first) {
		c.SpanMS = last.Sub(first).Milliseconds()
	}
	c.USD = math.Round((float64(c.InputTokens)/1e6*InputUSDPerMTok+float64(c.OutputTokens)/1e6*OutputUSDPerMTok)*1e6) / 1e6
	return c
}

// add merges two estimates without inventing overlapping spans.
func (c Cost) add(other Cost) Cost {
	c.USD += other.USD
	c.Tokens += other.Tokens
	c.InputTokens += other.InputTokens
	c.OutputTokens += other.OutputTokens
	c.Interactions += other.Interactions
	c.SpanMS = max(c.SpanMS, other.SpanMS)
	return c
}

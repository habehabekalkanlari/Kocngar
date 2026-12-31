package proxy

import (
	"github.com/saenel/ArtexFight/internal/report"
	"testing"
)

func TestRenderBackpressure(t *testing.T) {
	s := Shield{renderSlots: make(chan struct{}, 1)}
	s.renderSlots <- struct{}{}
	var ev report.Event
	ev.Step, ev.Route = 1, "backup"
	if reply := s.render(nil, &ev); !ev.Busy || reply.Code != 429 {
		t.Fatal("missing recorded overload retry")
	}
	ev.Busy = false
	ev.Mutation, ev.Verb, ev.WriteStep = "auth", "POST", 1
	if reply := s.render(nil, &ev); ev.Busy || reply.Code != 403 {
		t.Fatal("overload bypassed shadow write")
	}
	<-s.renderSlots
	ev.Mutation, ev.Verb = "", ""
	if reply := s.render(nil, &ev); ev.Busy || reply.Code != 200 || len(s.renderSlots) != 0 {
		t.Fatal("renderer failed to recover")
	}
}

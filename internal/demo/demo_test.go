package demo

import (
	"context"
	"testing"
	"time"
)

func TestSampleDataIsAcceptable(t *testing.T) {
	now := time.Now()
	for _, s := range Sources(now) {
		about := s.Describe()
		if err := about.Validate(); err != nil {
			t.Error(err)
		}
		if batch, err := s.Collect(context.Background()); err == nil && about.Check(batch, now) != nil {
			t.Error(about.ID, "would be refused")
		}
	}
}

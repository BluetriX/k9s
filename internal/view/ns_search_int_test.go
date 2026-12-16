// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProbeNamespace(t *testing.T) {
	probe := func(ctx context.Context, name, _ string) nsState {
		switch name {
		case "hit1", "hit2":
			return nsFound
		case "miss":
			return nsMissing
		case "hang":
			<-ctx.Done()
		}
		return nsUnknown
	}
	uu := map[string]struct {
		contexts, found, unknown []string
	}{
		"none":    {contexts: []string{"miss"}},
		"hits":    {contexts: []string{"hit2", "miss", "hit1"}, found: []string{"hit2", "hit1"}},
		"denied":  {contexts: []string{"miss", "denied"}, unknown: []string{"denied"}},
		"hanging": {contexts: []string{"hang", "hit1"}, found: []string{"hit1"}, unknown: []string{"hang"}},
		"empty":   {},
	}
	for k, u := range uu {
		t.Run(k, func(t *testing.T) {
			start := time.Now()
			found, unknown := probeNamespace(context.Background(), u.contexts, "fred", probe, 50*time.Millisecond)
			assert.Equal(t, u.found, found)
			assert.Equal(t, u.unknown, unknown)
			assert.Less(t, time.Since(start), 2*time.Second)
		})
	}
}

func TestProbeNamespaceParallel(t *testing.T) {
	probe := func(context.Context, string, string) nsState {
		time.Sleep(100 * time.Millisecond)
		return nsMissing
	}
	start := time.Now()
	probeNamespace(context.Background(), make([]string, 20), "fred", probe, time.Second)
	assert.Less(t, time.Since(start), time.Second)
}

func TestWithContext(t *testing.T) {
	uu := map[string]struct{ line, e string }{
		"plain":  {"pod fred", "pod @c1 fred"},
		"filter": {"dp fred /blee", "dp @c1 fred /blee"},
		"ns":     {"ns fred", "v1/pods @c1 fred"},
	}
	for k, u := range uu {
		t.Run(k, func(t *testing.T) {
			assert.Equal(t, u.e, withContext(u.line, "c1"))
		})
	}
}

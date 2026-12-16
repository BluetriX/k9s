// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNSIndex(t *testing.T) {
	var n nsIndex
	now := time.Now()
	assert.True(t, n.claim(now))
	assert.False(t, n.claim(now.Add(time.Minute)))
	assert.True(t, n.claim(now.Add(nsIndexExpiry)))

	n.set("c1", []string{"abc", "fred"})
	n.set("c2", []string{"abc", "abd"})
	assert.Len(t, n.names(), 3)

	uu := map[string]struct {
		line    string
		present []string
		e       []string
	}{
		"ns":      {line: "ns ab", e: []string{"c", "d"}},
		"pod":     {line: "pod ab", e: []string{"c", "d"}},
		"present": {line: "ns ab", present: []string{"c"}, e: []string{"d"}},
		"context": {line: "pod ab @c1"},
		"ctx":     {line: "ctx ab"},
		"xray":    {line: "xray dp ab"},
	}
	for k, u := range uu {
		t.Run(k, func(t *testing.T) {
			assert.ElementsMatch(t, u.e, suggestOtherNS(u.line, u.present, n.names()))
		})
	}
}

// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContextSelection(t *testing.T) {
	uu := map[string]struct {
		marked, e []string
	}{
		"no-marks":       {e: []string{"c2"}},
		"marks-only":     {marked: []string{"c4", "c1"}, e: []string{"c1", "c4"}},
		"current-first":  {marked: []string{"c1", "c3", "c4"}, e: []string{"c3", "c1", "c4"}},
		"single-current": {marked: []string{"c3"}, e: []string{"c3"}},
	}
	for k, u := range uu {
		t.Run(k, func(t *testing.T) {
			assert.Equal(t, u.e, contextSelection("c2", u.marked, "c3"))
		})
	}
}

// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"errors"
	"testing"
	"time"

	"github.com/derailed/k9s/internal/watch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConnectAll(t *testing.T) {
	connect := func(name string) (*watch.Factory, error) {
		time.Sleep(50 * time.Millisecond)
		if name == "bad" {
			return nil, errors.New("bad: boom")
		}
		return watch.NewFactory(nil), nil
	}
	var msgs []string
	report := func(m string) { msgs = append(msgs, m) }

	start := time.Now()
	ff, err := connectAll([]string{"c1", "c2", "c3", "c4", "c5", "c6"}, connect, report)
	require.NoError(t, err)
	assert.Len(t, ff, 6)
	assert.Less(t, time.Since(start), 250*time.Millisecond)
	assert.Equal(t, "Connecting to contexts 0/6 (0s)...", msgs[0])

	_, err = connectAll([]string{"c1", "bad"}, connect, report)
	require.ErrorContains(t, err, "boom")

	ff, err = connectAll(nil, connect, report)
	require.NoError(t, err)
	assert.Empty(t, ff)
}

func TestConnectProgress(t *testing.T) {
	pending := []string{"a", "b", "c", "d"}
	assert.Equal(t, "Connecting to contexts 1/5 (1s)...", connectProgress(5, pending, time.Second))
	assert.Equal(t, "Connecting to contexts 1/5 (3s) waiting for a, b, c and 1 more", connectProgress(5, pending, 3*time.Second))
	assert.Equal(t, "Connecting to contexts 4/5 (3s) waiting for a", connectProgress(5, pending[:1], 3*time.Second))
}

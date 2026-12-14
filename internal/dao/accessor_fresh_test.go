// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package dao_test

import (
	"testing"

	"github.com/derailed/k9s/internal/client"
	"github.com/derailed/k9s/internal/dao"
	"github.com/derailed/k9s/internal/watch"
	"github.com/stretchr/testify/assert"
)

func TestFreshAccessor(t *testing.T) {
	f1, f2 := watch.NewFactory(nil), watch.NewFactory(nil)
	shared, err := dao.AccessorFor(f1, client.PodGVR)
	assert.NoError(t, err)

	fresh := dao.FreshAccessor(shared, f2, client.PodGVR)
	assert.NotSame(t, shared, fresh)
	assert.IsType(t, shared, fresh)
	assert.Equal(t, client.PodGVR.String(), fresh.GVR())

	// The shared accessor stays bound to its own factory.
	assert.Same(t, f1, shared.(*dao.Pod).Factory)
	assert.Same(t, f2, fresh.(*dao.Pod).Factory)
}

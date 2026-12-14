// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package watch_test

import (
	"testing"

	"github.com/derailed/k9s/internal/watch"
	"github.com/stretchr/testify/assert"
)

func TestContextFactories(t *testing.T) {
	primary, beta := watch.NewFactory(nil), watch.NewFactory(nil)
	cf := watch.NewContextFactories()
	assert.False(t, cf.IsMulti())

	cf.Set([]string{"alpha", "beta"}, primary, map[string]*watch.Factory{"beta": beta})
	assert.True(t, cf.IsMulti())
	assert.Equal(t, "alpha", cf.Primary())
	assert.Equal(t, []string{"alpha", "beta"}, cf.Contexts())

	f, ok := cf.FactoryFor("alpha")
	assert.True(t, ok)
	assert.Same(t, primary, f)
	f, ok = cf.FactoryFor("beta")
	assert.True(t, ok)
	assert.Same(t, beta, f)

	cf.Reset(primary)
	assert.False(t, cf.IsMulti())
	assert.Empty(t, cf.Contexts())
	_, ok = cf.FactoryFor("beta")
	assert.False(t, ok)
}

func TestContextFactoriesNil(t *testing.T) {
	var cf *watch.ContextFactories
	assert.False(t, cf.IsMulti())
	assert.Nil(t, cf.Contexts())
}

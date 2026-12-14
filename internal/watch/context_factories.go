// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package watch

import (
	"maps"
	"slices"
	"sync"
)

// ContextFactories tracks one informer factory per active context.
// The primary context uses the app's main factory, the others get their own.
type ContextFactories struct {
	primary   string
	contexts  []string
	factories map[string]*Factory
	mx        sync.RWMutex
}

// NewContextFactories returns an empty multi-context registry.
func NewContextFactories() *ContextFactories {
	return &ContextFactories{
		factories: make(map[string]*Factory),
	}
}

// Set replaces the active contexts. The first context is the primary one and
// uses the app's own factory, which is never terminated here.
func (c *ContextFactories) Set(contexts []string, primary *Factory, others map[string]*Factory) {
	ff := make(map[string]*Factory, len(others)+1)
	for name, f := range others {
		ff[name] = f
	}
	if len(contexts) > 0 {
		ff[contexts[0]] = primary
	}

	c.mx.Lock()
	old := c.factories
	c.contexts, c.factories = slices.Clone(contexts), ff
	c.primary = ""
	if len(contexts) > 0 {
		c.primary = contexts[0]
	}
	c.mx.Unlock()

	for _, f := range old {
		if f == nil || f == primary || slices.Contains(slices.Collect(maps.Values(ff)), f) {
			continue
		}
		f.Terminate()
	}
}

// Reset stops all secondary factories and leaves multi-context mode.
func (c *ContextFactories) Reset(primary *Factory) {
	c.Set(nil, primary, nil)
}

// IsMulti returns true if more than one context is active.
func (c *ContextFactories) IsMulti() bool {
	if c == nil {
		return false
	}
	c.mx.RLock()
	defer c.mx.RUnlock()

	return len(c.contexts) > 1
}

// Primary returns the primary context name.
func (c *ContextFactories) Primary() string {
	c.mx.RLock()
	defer c.mx.RUnlock()

	return c.primary
}

// Contexts returns the active context names in display order.
func (c *ContextFactories) Contexts() []string {
	if c == nil {
		return nil
	}
	c.mx.RLock()
	defer c.mx.RUnlock()

	return slices.Clone(c.contexts)
}

// FactoryFor returns the factory of a given context.
func (c *ContextFactories) FactoryFor(ctx string) (*Factory, bool) {
	c.mx.RLock()
	defer c.mx.RUnlock()

	f, ok := c.factories[ctx]

	return f, ok
}

// SetActiveNS switches the namespace on all secondary factories.
func (c *ContextFactories) SetActiveNS(ns string) {
	c.mx.RLock()
	defer c.mx.RUnlock()

	for name, f := range c.factories {
		if name == c.primary {
			continue
		}
		if err := f.SetActiveNS(ns); err != nil {
			continue
		}
	}
}

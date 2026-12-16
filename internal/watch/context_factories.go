// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package watch

import (
	"fmt"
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
	filter    string
	scoped    bool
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
	if !slices.Contains(contexts, c.filter) {
		c.filter = ""
	}
	c.mx.Unlock()

	for _, f := range old {
		if f == nil || f == primary || slices.Contains(slices.Collect(maps.Values(ff)), f) {
			continue
		}
		f.Terminate()
	}
}

// Add activates one more context. It returns false if multi-context mode is off.
func (c *ContextFactories) Add(name string, f *Factory) bool {
	c.mx.Lock()
	defer c.mx.Unlock()

	if len(c.contexts) < 2 || slices.Contains(c.contexts, name) {
		return false
	}
	c.contexts = append(c.contexts, name)
	c.factories[name] = f

	return true
}

// Reset stops all secondary factories and leaves multi-context mode.
func (c *ContextFactories) Reset(primary *Factory) {
	c.Set(nil, primary, nil)
}

// Scoped returns a registry limited to one context, e.g. for a drill-down
// from a multi-context row. Its rows keep the context prefix.
func (c *ContextFactories) Scoped(ctx string) (*ContextFactories, bool) {
	f, ok := c.FactoryFor(ctx)
	if !ok {
		return nil, false
	}

	return &ContextFactories{
		primary:   ctx,
		contexts:  []string{ctx},
		factories: map[string]*Factory{ctx: f},
		scoped:    true,
	}, true
}

// IsMulti returns true if more than one context is active or the registry is
// scoped to a single context of a multi-context view.
func (c *ContextFactories) IsMulti() bool {
	if c == nil {
		return false
	}
	c.mx.RLock()
	defer c.mx.RUnlock()

	return len(c.contexts) > 1 || (c.scoped && len(c.contexts) == 1)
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

// Active returns the contexts to list, honoring the context filter.
func (c *ContextFactories) Active() []string {
	if c == nil {
		return nil
	}
	c.mx.RLock()
	defer c.mx.RUnlock()

	if c.filter != "" {
		return []string{c.filter}
	}

	return slices.Clone(c.contexts)
}

// Filter returns the context filter, blank for all contexts.
func (c *ContextFactories) Filter() string {
	c.mx.RLock()
	defer c.mx.RUnlock()

	return c.filter
}

// SetFilter limits listings to one context, blank shows all contexts.
func (c *ContextFactories) SetFilter(ctx string) error {
	c.mx.Lock()
	defer c.mx.Unlock()

	if ctx != "" && !slices.Contains(c.contexts, ctx) {
		return fmt.Errorf("context %q is not active", ctx)
	}
	c.filter = ctx

	return nil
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

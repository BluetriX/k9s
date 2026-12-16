// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"time"

	"github.com/derailed/k9s/internal/client"
	"github.com/derailed/k9s/internal/watch"
)

// focusDelay debounces cluster info loads while scrolling over rows.
const focusDelay = 250 * time.Millisecond

// focusContext makes the cluster info follow the context of the first path that
// carries a context prefix. Without one the context filter or the primary
// context is used. Must be called from the UI goroutine.
func (a *App) focusContext(paths ...string) {
	cf := a.ctxFactories
	if !cf.IsMulti() {
		a.focusCtx.Store(nil)
		return
	}

	name := cf.Filter()
	if name == "" {
		name = cf.Primary()
	}
	for _, p := range paths {
		if ctx, _, ok := client.SplitContextPath(p, cf.Contexts()); ok {
			name = ctx
			break
		}
	}
	if name == a.focusedContext() {
		return
	}
	a.focusCtx.Store(&name)
	a.clusterInfo().focusChanged()

	if a.focusTimer != nil {
		a.focusTimer.Stop()
	}
	a.focusTimer = time.AfterFunc(focusDelay, func() {
		// Warm up the access checks, the UI goroutine reads them from the cache.
		a.clusterInfo().hasMetrics()
		a.UpdateClusterInfo()
	})
}

// focusedContext returns the context shown in the cluster info.
func (a *App) focusedContext() string {
	if a.ctxFactories.IsMulti() {
		if n := a.focusCtx.Load(); n != nil {
			if _, ok := a.ctxFactories.FactoryFor(*n); ok {
				return *n
			}
		}
		return a.ctxFactories.Primary()
	}

	return a.Config.K9s.ActiveContextName()
}

// focusFactory returns the factory of the focused context.
func (a *App) focusFactory() *watch.Factory {
	if a.ctxFactories.IsMulti() {
		if f, ok := a.ctxFactories.FactoryFor(a.focusedContext()); ok && f != nil {
			return f
		}
	}

	return a.factory
}

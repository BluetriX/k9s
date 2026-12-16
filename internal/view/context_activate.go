// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/derailed/k9s/internal/watch"
)

const (
	// connectTick is how often the connection progress is updated.
	connectTick = 500 * time.Millisecond

	// connectTimeout limits the reachability check of a context.
	connectTimeout = 10 * time.Second

	// statusDrawDelay gives a status message time to show up before the
	// context switch keeps the UI goroutine busy.
	statusDrawDelay = 100 * time.Millisecond
)

type connectResult struct {
	name    string
	factory *watch.Factory
	err     error
}

// connectProgress describes the state of pending connections.
func connectProgress(total int, pending []string, elapsed time.Duration) string {
	msg := fmt.Sprintf("Connecting to contexts %d/%d (%ds)", total-len(pending), total, int(elapsed.Seconds()))
	if elapsed < 2*time.Second || len(pending) == 0 {
		return msg + "..."
	}
	const maxNames = 3
	msg += " waiting for " + strings.Join(pending[:min(len(pending), maxNames)], ", ")
	if n := len(pending) - maxNames; n > 0 {
		msg += fmt.Sprintf(" and %d more", n)
	}

	return msg
}

// connectAll connects to all contexts in parallel and reports the progress.
// If one fails, the other new connections are closed again.
func connectAll(names []string, connect func(string) (*watch.Factory, error), report func(string)) (map[string]*watch.Factory, error) {
	ch := make(chan connectResult, len(names))
	for _, name := range names {
		go func() {
			f, err := connect(name)
			ch <- connectResult{name: name, factory: f, err: err}
		}()
	}

	var (
		start   = time.Now()
		pending = slices.Clone(names)
		ff      = make(map[string]*watch.Factory, len(names))
		errs    []error
		tick    = time.NewTicker(connectTick)
	)
	defer tick.Stop()
	for len(pending) > 0 {
		report(connectProgress(len(names), pending, time.Since(start)))
		select {
		case r := <-ch:
			pending = slices.DeleteFunc(pending, func(n string) bool { return n == r.name })
			if r.err != nil {
				errs = append(errs, r.err)
				continue
			}
			ff[r.name] = r.factory
		case <-tick.C:
		}
	}
	if len(errs) > 0 {
		terminateAll(ff)
		return nil, errors.Join(errs...)
	}

	return ff, nil
}

func terminateAll(ff map[string]*watch.Factory) {
	for _, f := range ff {
		if f != nil {
			f.Terminate()
		}
	}
}

// activateContexts activates the given contexts and calls then afterwards. The
// first context becomes the primary one, the others get their own connection
// and factory. Connecting happens off the UI goroutine. The result is dropped
// if the user ran another command or changed the view in the meantime.
func (a *App) activateContexts(names []string, then func()) {
	var (
		seq    = a.nsSearch.Add(1)
		top    = a.Content.Top()
		ns     = a.Config.ActiveNamespace()
		others = make(map[string]*watch.Factory, len(names))
		fresh  = []string{names[0]}
	)
	for _, name := range names[1:] {
		if f, ok := a.ctxFactories.FactoryFor(name); ok && f != a.factory {
			others[name] = f
			continue
		}
		fresh = append(fresh, name)
	}

	go func() {
		ff, err := connectAll(
			fresh,
			func(name string) (*watch.Factory, error) {
				// An unreachable context would block the UI during the switch.
				if err := a.checkContext(name); err != nil {
					return nil, err
				}
				if name == names[0] {
					// The primary context uses the app factory.
					return nil, nil
				}
				return a.newContextFactory(name, ns)
			},
			func(msg string) {
				if a.nsSearch.Load() == seq {
					a.Flash().Info(msg)
				}
			},
		)
		if err != nil {
			if a.nsSearch.Load() == seq {
				a.Flash().Err(err)
			}
			return
		}
		if a.nsSearch.Load() == seq {
			a.Flash().Infof("Switching to %s...", strings.Join(names, ", "))
			time.Sleep(statusDrawDelay)
		}
		a.QueueUpdateDraw(func() {
			if a.nsSearch.Load() != seq || a.Content.Top() != top {
				terminateAll(ff)
				return
			}
			for name, f := range ff {
				if f != nil {
					others[name] = f
				}
			}
			if err := a.applyContexts(names, others); err != nil {
				a.Flash().Err(err)
				return
			}
			if then != nil {
				then()
			}
		})
	}()
}

// checkContext returns an error if the api server of a context does not answer.
func (a *App) checkContext(name string) error {
	dial, err := a.dialContext(name, connectTimeout)
	if err == nil {
		_, err = dial.Discovery().ServerVersion()
	}
	if err != nil {
		return fmt.Errorf("context %q: %w", name, err)
	}

	return nil
}

// applyContexts switches to the given, already connected contexts.
func (a *App) applyContexts(names []string, others map[string]*watch.Factory) error {
	if len(names) == 1 {
		a.ctxFactories.Reset(a.factory)
		return useContext(a, names[0])
	}
	a.focusCtx.Store(nil)
	// Register before switching, the new view picks the factories up on start.
	a.ctxFactories.Set(names, a.factory, others)
	if err := useContext(a, names[0]); err != nil {
		a.ctxFactories.Reset(a.factory)
		return err
	}
	a.Flash().Infof("Using contexts %s", strings.Join(names, ", "))

	return nil
}

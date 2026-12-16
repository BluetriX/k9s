// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/derailed/k9s/internal/client"
	"github.com/derailed/k9s/internal/dao"
	"github.com/derailed/k9s/internal/slogs"
	"github.com/derailed/k9s/internal/view/cmd"
	"github.com/derailed/k9s/internal/watch"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	// nsProbeTimeout limits the namespace lookup, e.g. for unreachable clusters.
	nsProbeTimeout = 5 * time.Second

	// nsProbeGrace is how long slower contexts may still answer after a first hit.
	nsProbeGrace = time.Second
)

type nsState int

const (
	nsUnknown nsState = iota // unreachable or access denied
	nsMissing
	nsFound
)

// nsProbe checks if a namespace exists in a context.
type nsProbe func(ctx context.Context, contextName, ns string) nsState

// probeNamespace checks all contexts in parallel. Both results keep the order
// of the given contexts.
func probeNamespace(ctx context.Context, contexts []string, ns string, probe nsProbe, grace time.Duration) (found, unknown []string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct {
		idx   int
		state nsState
	}
	ch := make(chan result, len(contexts))
	for i, name := range contexts {
		go func() {
			ch <- result{idx: i, state: probe(ctx, name, ns)}
		}()
	}

	states := make([]nsState, len(contexts))
	var late <-chan time.Time
loop:
	for range contexts {
		select {
		case r := <-ch:
			states[r.idx] = r.state
			if r.state == nsFound && late == nil {
				late = time.After(grace)
			}
		case <-late:
			break loop
		case <-ctx.Done():
			break loop
		}
	}
	for i, name := range contexts {
		switch states[i] {
		case nsFound:
			found = append(found, name)
		case nsUnknown:
			unknown = append(unknown, name)
		case nsMissing:
		}
	}

	return found, unknown
}

// typedNS returns the namespace of a typed command like `pod fred` or `ns fred`.
func (c *Command) typedNS(line string) (string, bool) {
	p := cmd.NewInterpreter(line)
	if _, ok := p.HasContext(); ok || p.IsContextCmd() {
		return "", false
	}
	if !p.IsNamespaceCmd() {
		gvr, _, _, err := c.viewMetaFor(p)
		if err != nil {
			return "", false
		}
		if ok, err := dao.MetaAccess.IsNamespaced(gvr); !ok || err != nil {
			return "", false
		}
	}
	ns, ok := p.NSArg()
	if !ok || client.IsClusterWide(ns) || client.IsClusterScoped(ns) {
		return "", false
	}

	return ns, true
}

// withContext adds a context to a typed command. `ns fred` lists pods, just
// like it does without a context.
func withContext(line, contextName string) string {
	p := cmd.NewInterpreter(line)
	first, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
	if p.IsNamespaceCmd() {
		first = client.PodGVR.String()
	}

	return strings.TrimSpace(first + " @" + contextName + " " + strings.TrimSpace(rest))
}

// gotoTyped runs a typed command. If its namespace does not exist in the active
// contexts, all other contexts of the kubeconfig are searched in parallel.
func (a *App) gotoTyped(line string) {
	seq := a.nsSearch.Add(1)
	run := func() { a.gotoResource(line, "", true, true) }

	if a.Conn() == nil || !a.Conn().ConnectionOK() || a.factory == nil {
		run()
		return
	}
	ns, ok := a.command.typedNS(line)
	if !ok {
		run()
		return
	}

	var (
		multi   = a.ctxFactories.IsMulti()
		filter  = a.ctxFactories.Filter()
		current = a.Config.K9s.ActiveContextName()
		active  = []string{current}
	)
	if multi {
		active = a.ctxFactories.Contexts()
	}
	// Usually cached already by the prompt suggestions.
	if nn, err := a.Conn().ValidNamespaceNames(); err == nil && (filter == "" || filter == current) {
		if _, ok := nn[ns]; ok {
			run()
			return
		}
	}
	all, err := a.contextNames()
	if err != nil {
		run()
		return
	}
	slices.Sort(all)
	others := slices.DeleteFunc(all, func(n string) bool { return slices.Contains(active, n) })

	top := a.Content.Top()
	a.Flash().Infof("Searching namespace %q...", ns)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nsProbeTimeout)
		defer cancel()
		// done applies the result unless the user moved on in the meantime.
		done := func(f func(), drop func()) {
			a.QueueUpdateDraw(func() {
				if a.nsSearch.Load() != seq || a.Content.Top() != top {
					if drop != nil {
						drop()
					}
					return
				}
				f()
			})
		}

		found, unknown := probeNamespace(ctx, active, ns, a.probeNS, nsProbeGrace)
		if len(found) > 0 || len(unknown) > 0 {
			done(func() {
				if filter != "" && len(found) > 0 && !slices.Contains(found, filter) {
					_ = a.ctxFactories.SetFilter("")
				}
				run()
			}, nil)
			return
		}

		found, unknown = probeNamespace(ctx, others, ns, a.probeNS, nsProbeGrace)
		if len(found) == 0 {
			// Stay on the current view, an empty one would hide the message.
			done(func() {
				msg := fmt.Sprintf("Namespace %q not found in any context", ns)
				if len(unknown) > 0 {
					msg += fmt.Sprintf(" (no answer from %s)", strings.Join(unknown, ", "))
				}
				a.Flash().Warn(msg)
			}, nil)
			return
		}
		if !multi {
			done(func() { a.openInContexts(line, ns, found) }, nil)
			return
		}

		// Connect off the UI goroutine, then add the contexts to the active ones.
		ff := make(map[string]*watch.Factory, len(found))
		for _, name := range found {
			f, err := a.newContextFactory(name, ns)
			if err != nil {
				slog.Warn("Unable to add context", slogs.Context, name, slogs.Error, err)
				continue
			}
			ff[name] = f
		}
		done(func() {
			for _, name := range found {
				if f, ok := ff[name]; ok && !a.ctxFactories.Add(name, f) {
					f.Terminate()
				}
			}
			_ = a.ctxFactories.SetFilter("")
			run()
			a.Flash().Infof("Namespace %q found in %s", ns, strings.Join(found, ", "))
		}, func() {
			for _, f := range ff {
				f.Terminate()
			}
		})
	}()
}

// openInContexts leaves the current context for the ones having the namespace.
func (a *App) openInContexts(line, ns string, contexts []string) {
	if len(contexts) == 1 {
		a.gotoResource(withContext(line, contexts[0]), "", true, true)
	} else {
		a.activateContexts(contexts, func() {
			a.gotoResource(line, "", true, true)
			a.Flash().Infof("Namespace %q found in %s", ns, strings.Join(contexts, ", "))
		})
		return
	}
	a.Flash().Infof("Namespace %q found in %s", ns, strings.Join(contexts, ", "))
}

// dialContext returns a short-lived client that leaves the active connections alone.
func (a *App) dialContext(contextName string, timeout time.Duration) (kubernetes.Interface, error) {
	cfg := client.NewConfig(a.Conn().Config().Flags())
	if err := cfg.SwitchContext(contextName); err != nil {
		return nil, err
	}
	rc, err := cfg.RESTConfig()
	if err != nil {
		return nil, err
	}
	rc.Timeout = timeout

	return kubernetes.NewForConfig(rc)
}

// probeNS looks a namespace up without touching the active connections.
func (a *App) probeNS(ctx context.Context, contextName, ns string) nsState {
	err := func() error {
		dial, err := a.dialContext(contextName, nsProbeTimeout)
		if err != nil {
			return err
		}
		_, err = dial.CoreV1().Namespaces().Get(ctx, ns, metav1.GetOptions{})
		return err
	}()
	switch {
	case err == nil:
		return nsFound
	case apierrors.IsNotFound(err):
		return nsMissing
	default:
		slog.Warn("Namespace lookup failed", slogs.Context, contextName, slogs.Namespace, ns, slogs.Error, err)
		return nsUnknown
	}
}

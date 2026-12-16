// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package view

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/derailed/k9s/internal/client"
	"github.com/derailed/k9s/internal/slogs"
	"github.com/derailed/k9s/internal/view/cmd"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// nsIndexExpiry is how long the namespaces of all contexts are reused.
const nsIndexExpiry = 5 * time.Minute

// nsIndex tracks the namespaces of all kubeconfig contexts for the prompt
// suggestions.
type nsIndex struct {
	mx       sync.RWMutex
	contexts map[string][]string
	loaded   time.Time
}

// claim returns true if the index is stale and the caller has to load it.
func (n *nsIndex) claim(now time.Time) bool {
	n.mx.Lock()
	defer n.mx.Unlock()

	if !n.loaded.IsZero() && now.Sub(n.loaded) < nsIndexExpiry {
		return false
	}
	n.loaded = now

	return true
}

func (n *nsIndex) set(contextName string, nss []string) {
	n.mx.Lock()
	defer n.mx.Unlock()

	if n.contexts == nil {
		n.contexts = make(map[string][]string)
	}
	n.contexts[contextName] = nss
}

func (n *nsIndex) names() client.NamespaceNames {
	n.mx.RLock()
	defer n.mx.RUnlock()

	nn := make(client.NamespaceNames)
	for _, nss := range n.contexts {
		for _, ns := range nss {
			nn[ns] = struct{}{}
		}
	}

	return nn
}

// suggestOtherNS completes namespaces of other contexts, skipping the
// suggestions already present. Commands that stay in one context get none.
func suggestOtherNS(line string, present []string, nn client.NamespaceNames) []string {
	p := cmd.NewInterpreter(line)
	if _, ok := p.HasContext(); ok || p.IsXrayCmd() || p.IsContextCmd() {
		return nil
	}

	return slices.DeleteFunc(cmd.SuggestSubCommand(line, nn, nil), func(s string) bool {
		return slices.Contains(present, s)
	})
}

// refreshNSIndex loads the namespaces of all contexts in parallel, off the UI
// goroutine. Contexts show up in the suggestions as soon as they answered.
func (a *App) refreshNSIndex() {
	if a.Conn() == nil || a.factory == nil || !a.nsIndex.claim(time.Now()) {
		return
	}
	go func() {
		names, err := a.contextNames()
		if err != nil {
			slog.Warn("Unable to list contexts", slogs.Error, err)
			return
		}
		for _, name := range names {
			go a.indexContext(name)
		}
	}()
}

func (a *App) indexContext(name string) {
	dial, err := a.dialContext(name, nsProbeTimeout)
	if err != nil {
		slog.Warn("Namespace suggestions failed", slogs.Context, name, slogs.Error, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), nsProbeTimeout)
	defer cancel()
	// Version 0 is served from the api server cache.
	nn, err := dial.CoreV1().Namespaces().List(ctx, metav1.ListOptions{ResourceVersion: "0"})
	if err != nil {
		slog.Warn("Namespace suggestions failed", slogs.Context, name, slogs.Error, err)
		return
	}
	nss := make([]string, 0, len(nn.Items))
	for i := range nn.Items {
		nss = append(nss, nn.Items[i].Name)
	}
	a.nsIndex.set(name, nss)

	// Offer late results if the user is waiting for a suggestion.
	a.QueueUpdateDraw(func() {
		if b := a.CmdBuff(); b.IsActive() && !b.Empty() && b.GetSuggestion() == "" {
			b.Notify(false)
		}
	})
}

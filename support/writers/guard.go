package writers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
)

var (
	ErrBusy        = errors.New("writes temporarily unavailable during another write or deployment; retry shortly")
	ErrUnavailable = errors.New("production writer coordination is unavailable")
)

type Guard struct {
	Path        string
	InheritedFD string
	Required    bool
	inherited   sync.Mutex
}

type contextKey struct{}
type lease struct {
	path   string
	active atomic.Bool
}

func (g *Guard) Acquire(ctx context.Context) (context.Context, func(), error) {
	noop := func() {}
	if err := ctx.Err(); err != nil {
		return ctx, noop, err
	}
	if g.Path == "" {
		if g.Required || g.InheritedFD != "" {
			return ctx, noop, ErrUnavailable
		}
		return ctx, noop, nil
	}
	if !filepath.IsAbs(g.Path) || filepath.Clean(g.Path) != g.Path {
		return ctx, noop, ErrUnavailable
	}
	if held, ok := ctx.Value(contextKey{}).(*lease); ok && held.path == g.Path && held.active.Load() {
		return ctx, noop, nil
	}
	if err := g.checkHold(); err != nil {
		return ctx, noop, err
	}
	fd := -1
	if g.InheritedFD != "" {
		var err error
		fd, err = strconv.Atoi(g.InheritedFD)
		if err != nil || fd < 3 {
			return ctx, noop, ErrUnavailable
		}
		if !g.inherited.TryLock() {
			return ctx, noop, ErrBusy
		}
	}
	unlock, err := lock(g.Path, fd)
	if err != nil {
		if fd >= 0 {
			g.inherited.Unlock()
		}
		return ctx, noop, err
	}
	if fd >= 0 {
		release := unlock
		unlock = func() { release(); g.inherited.Unlock() }
	}
	if err := g.checkHold(); err != nil {
		unlock()
		return ctx, noop, err
	}
	if err := ctx.Err(); err != nil {
		unlock()
		return ctx, noop, err
	}
	held := &lease{path: g.Path}
	held.active.Store(true)
	return context.WithValue(ctx, contextKey{}, held), func() {
		if held.active.Swap(false) {
			unlock()
		}
	}, nil
}

func (g *Guard) checkHold() error {
	_, err := os.Lstat(filepath.Join(filepath.Dir(g.Path), "deployment-maintenance.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ErrUnavailable
	}
	return ErrBusy
}

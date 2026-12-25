// Package purge permanently deletes todos and projects that have been in the
// trash for Retention.
package purge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	// Retention is how long the trash keeps an item. An item is purged once it
	// has been there this long.
	Retention = 30 * 24 * time.Hour
	// DefaultInterval is the time between two runs.
	DefaultInterval = time.Hour
	// batchSize limits each transaction, so that requests can write in between.
	batchSize = 100
)

// Store deletes expired trash. Each call is one transaction that purges up to
// limit items that were trashed at cutoff or before, and returns how many.
type Store interface {
	// PurgeExpiredProjects deletes projects with everything in them and their
	// activity rows. It emits no event.
	PurgeExpiredProjects(ctx context.Context, cutoff time.Time, limit int) (int, error)
	// PurgeExpiredTodos deletes todos that weren't trashed with their project,
	// keeping their activity rows. Each emits TodoPurged at now, with the
	// reason retention and the user who trashed it as the actor.
	PurgeExpiredTodos(ctx context.Context, cutoff, now time.Time, limit int) (int, error)
}

// Config is what a Purger needs.
type Config struct {
	Store    Store
	Interval time.Duration    // 0 means DefaultInterval
	Now      func() time.Time // nil means time.Now
	Logger   *slog.Logger     // nil means slog.Default()
}

// Purger empties expired trash in the background.
type Purger struct {
	store    Store
	interval time.Duration
	now      func() time.Time
	logger   *slog.Logger
}

// Result counts what one run purged. The todos of a purged project aren't
// counted in Todos.
type Result struct {
	Projects int
	Todos    int
}

// New returns a Purger.
func New(c Config) (*Purger, error) {
	switch {
	case c.Store == nil:
		return nil, errors.New("new purger: no Store")
	case c.Interval < 0:
		return nil, fmt.Errorf("new purger: negative interval %s", c.Interval)
	}
	if c.Interval == 0 {
		c.Interval = DefaultInterval
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	return &Purger{store: c.Store, interval: c.Interval, now: c.Now, logger: c.Logger}, nil
}

// Run purges at once and then every interval, until ctx is done. A failed run
// is logged and retried at the next one.
func (p *Purger) Run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		result, err := p.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			p.logger.Error("purge trash", "error", err.Error())
		}
		if result != (Result{}) {
			p.logger.Info("purged trash", "projects", result.Projects, "todos", result.Todos)
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// RunOnce purges everything that has expired. Projects go first, and a failure
// there doesn't stop the todos.
func (p *Purger) RunOnce(ctx context.Context) (Result, error) {
	now := model.TruncateTime(p.now())
	cutoff := now.Add(-Retention)
	projects, projectsErr := drain(ctx, func() (int, error) {
		return p.store.PurgeExpiredProjects(ctx, cutoff, batchSize)
	})
	todos, todosErr := drain(ctx, func() (int, error) {
		return p.store.PurgeExpiredTodos(ctx, cutoff, now, batchSize)
	})
	return Result{Projects: projects, Todos: todos}, errors.Join(projectsErr, todosErr)
}

// drain calls batch until it purges less than a full batch.
func drain(ctx context.Context, batch func() (int, error)) (int, error) {
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := batch()
		total += n
		if err != nil || n < batchSize {
			return total, err
		}
	}
}

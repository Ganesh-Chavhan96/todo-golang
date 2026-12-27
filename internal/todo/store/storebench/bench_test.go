// Package storebench_test measures the write path of the todo store on a real
// database.
package storebench_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqsx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/relay"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

const (
	benchWriters  = 64
	benchReaders  = 16
	benchProjects = 8
	// requestTimeout stands for the deadline of a request, which turns a write
	// that waits too long for the writer into a 503.
	requestTimeout = 5 * time.Second
)

// benchSender hands each event of the relay to the projection, as the queue and
// the consumer do.
type benchSender struct{ events chan string }

func (s benchSender) Send(ctx context.Context, _ string, m sqsx.Message) (string, error) {
	select {
	case s.events <- m.DedupID:
		return m.DedupID, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func benchID() string { return uuid.Must(uuid.NewV7()).String() }

// BenchmarkConcurrentWrites runs b.N writes (create, update and move, each with
// its outbox insert) from benchWriters goroutines, while others list todos and
// the relay and the projection work on the same database. It reports the write
// throughput and latency percentiles, the writes that failed and the events that
// the relay had not sent when the writes ended, and the throughput counted until
// the activity feed had every event.
//
//	go test -run '^$' -bench ConcurrentWrites -benchtime 5000x ./internal/todo/store/storebench/
func BenchmarkConcurrentWrites(b *testing.B) {
	ctx := b.Context()
	db, err := sqlitex.Open(ctx, filepath.Join(b.TempDir(), "todo.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := sqlitex.Migrate(ctx, db.Write, migrations.FS); err != nil {
		b.Fatal(err)
	}
	s := store.New(db)

	now := time.Now
	projects := make([]string, benchProjects)
	for i := range projects {
		projects[i] = benchID()
		if err := s.CreateProject(ctx, model.Project{
			ID: projects[i], OwnerID: "owner", Name: "Project", CreatedAt: now(), UpdatedAt: now(),
		}); err != nil {
			b.Fatal(err)
		}
	}
	create := func(ctx context.Context, project string) (model.Todo, error) {
		at := now()
		return s.CreateTodo(ctx, model.Todo{
			ID: benchID(), ProjectID: project, Title: "Title", Status: model.TodoPending,
			Priority: model.PriorityMedium, CreatorID: "owner", CreatedAt: at, UpdatedAt: at,
		})
	}
	owned := make([]model.Todo, benchWriters)
	for i := range owned {
		if owned[i], err = create(ctx, projects[i%benchProjects]); err != nil {
			b.Fatal(err)
		}
	}

	stop, cancel := context.WithCancel(ctx)
	var background sync.WaitGroup
	sender := benchSender{events: make(chan string, 1024)}
	r, err := relay.New(relay.Config{
		Store: s, Sender: sender, QueueURL: "q", Interval: 10 * time.Millisecond,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		b.Fatal(err)
	}
	background.Go(func() { r.Run(stop) })
	background.Go(func() {
		for {
			select {
			case <-stop.Done():
				return
			case id := <-sender.events:
				e := model.Event{
					EventID: id, ProjectID: projects[0], Seq: 1, Type: "TodoCreated", ActorID: "owner",
					OccurredAt: now(), Data: []byte(`{}`),
				}
				if err := s.AddActivity(stop, e); err != nil && stop.Err() == nil {
					b.Error(err)
				}
			}
		}
	})
	var reads atomic.Int64
	for reader := range benchReaders {
		background.Go(func() {
			for n := reader; stop.Err() == nil; n++ {
				_, err := s.ListTodos(stop, projects[n%benchProjects],
					model.TodoFilter{Sort: model.TodoSortPosition}, now(), nil, 20)
				if err != nil && stop.Err() == nil {
					b.Error(err)
					return
				}
				reads.Add(1)
				time.Sleep(5 * time.Millisecond)
			}
		})
	}

	var (
		next, failed atomic.Int64
		writers      sync.WaitGroup
		latencies    = make([]time.Duration, b.N)
		firstError   sync.Once
	)
	// count returns the number of rows of a table.
	count := func(table string) (n int) {
		if err := db.Read.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			b.Fatal(err)
		}
		return n
	}
	b.ResetTimer()
	began := time.Now()
	for w := range benchWriters {
		writers.Go(func() {
			todo := owned[w]
			for {
				i := int(next.Add(1)) - 1
				if i >= b.N {
					return
				}
				request, done := context.WithTimeout(ctx, requestTimeout)
				start := time.Now()
				var err error
				switch i % 3 {
				case 0:
					_, err = create(request, todo.ProjectID)
				case 1:
					title := fmt.Sprintf("Title %d", i)
					var updated model.Todo
					updated, err = s.UpdateTodo(request, todo.ID, "owner",
						model.TodoPatch{Title: &title, Version: todo.Version}, now())
					if err == nil {
						todo = updated
					}
				default:
					status := []model.TodoStatus{model.TodoPending, model.TodoInProgress, model.TodoDone}[(i/3)%3]
					var moved model.Todo
					moved, err = s.MoveTodo(request, todo.ID, "owner", model.TodoMove{Status: status}, now())
					if err == nil {
						todo = moved
					}
				}
				latencies[i] = time.Since(start)
				done()
				// A write that timed out may still have committed.
				if errors.As(err, &model.ConflictError{}) {
					todo, err = s.Todo(ctx, todo.ID, "owner")
				}
				if err != nil {
					failed.Add(1)
					firstError.Do(func() { b.Log("first failed write:", err) })
				}
			}
		})
	}
	writers.Wait()
	b.StopTimer()
	elapsed := b.Elapsed()
	stats, err := s.OutboxStats(ctx)
	if err != nil {
		b.Fatal(err)
	}
	// The work ends when the activity feed has every event.
	for start := time.Now(); count("activity") < count("outbox"); time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > time.Minute {
			b.Fatal("the events were not all delivered")
		}
	}
	delivered := time.Since(began)
	cancel()
	background.Wait()

	slices.Sort(latencies)
	percentile := func(p int) float64 {
		return float64(latencies[(len(latencies)-1)*p/100]) / float64(time.Millisecond)
	}
	b.ReportMetric(float64(b.N)/elapsed.Seconds(), "writes/s")
	b.ReportMetric(float64(b.N)/delivered.Seconds(), "delivered/s")
	b.ReportMetric(float64(reads.Load())/elapsed.Seconds(), "reads/s")
	b.ReportMetric(percentile(50), "p50-ms")
	b.ReportMetric(percentile(95), "p95-ms")
	b.ReportMetric(percentile(99), "p99-ms")
	b.ReportMetric(float64(failed.Load()), "errors")
	b.ReportMetric(float64(stats.Unsent), "unsent-at-end")
}

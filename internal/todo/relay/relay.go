// Package relay publishes the events of the outbox to the SQS FIFO queue, and
// deletes sent rows after Retention.
package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqsx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	// Retention is how long the outbox keeps a sent event, for replays.
	Retention = 7 * 24 * time.Hour
	// DefaultInterval is the time between two polls of the outbox.
	DefaultInterval = time.Second

	cleanupInterval = time.Hour
	batchSize       = 100
	sendTimeout     = 5 * time.Second
	minBackoff      = time.Second
	maxBackoff      = time.Minute
	// maxFailures ends a run, since the queue is then probably down.
	maxFailures = 5

	tracerName = "github.com/Ganesh-Chavhan96/todo-golang/internal/todo/relay"
)

// Sender sends a message to a queue, such as *sqsx.Client.
type Sender interface {
	Send(ctx context.Context, queueURL string, m sqsx.Message) (string, error)
}

// Config is what a Relay needs.
type Config struct {
	Store    model.OutboxStore
	Sender   Sender
	QueueURL string
	Interval time.Duration    // 0 means DefaultInterval
	Now      func() time.Time // nil means time.Now
	Logger   *slog.Logger     // nil means slog.Default()
	Meter    metric.Meter     // nil records nothing
}

// Relay publishes the outbox. Run, RunOnce and Replay must not be called
// concurrently on one Relay.
type Relay struct {
	store      model.OutboxStore
	sender     Sender
	queueURL   string
	interval   time.Duration
	now        func() time.Time
	logger     *slog.Logger
	sendErrors metric.Int64Counter

	backoff     map[string]backoff // by project ID, of the projects whose last send failed
	nextCleanup time.Time
}

type backoff struct {
	failures int
	retryAt  time.Time
}

// New returns a Relay, and registers its metrics on the meter.
func New(c Config) (*Relay, error) {
	switch {
	case c.Store == nil:
		return nil, errors.New("new relay: no Store")
	case c.Sender == nil:
		return nil, errors.New("new relay: no Sender")
	case c.QueueURL == "":
		return nil, errors.New("new relay: no QueueURL")
	case c.Interval < 0:
		return nil, fmt.Errorf("new relay: negative interval %s", c.Interval)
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
	if c.Meter == nil {
		c.Meter = metricnoop.NewMeterProvider().Meter("")
	}
	r := &Relay{
		store: c.Store, sender: c.Sender, queueURL: c.QueueURL, interval: c.Interval,
		now: c.Now, logger: c.Logger, backoff: map[string]backoff{},
	}
	if err := r.register(c.Meter); err != nil {
		return nil, fmt.Errorf("new relay: %w", err)
	}
	return r, nil
}

func (r *Relay) register(meter metric.Meter) error {
	var err error
	if r.sendErrors, err = meter.Int64Counter("outbox_send_errors_total",
		metric.WithDescription("Failed sends of outbox events to the queue.")); err != nil {
		return err
	}
	// So that the series exists before the first failure.
	r.sendErrors.Add(context.Background(), 0)

	unsent, err := meter.Int64ObservableGauge("outbox_unsent",
		metric.WithDescription("Events in the outbox that are not sent yet."))
	if err != nil {
		return err
	}
	lag, err := meter.Float64ObservableGauge("outbox_lag_seconds",
		metric.WithDescription("Age of the oldest unsent event, or 0."))
	if err != nil {
		return err
	}
	_, err = meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		stats, err := r.store.OutboxStats(ctx)
		if err != nil {
			return err
		}
		var age time.Duration
		if stats.Unsent > 0 {
			age = max(r.now().Sub(stats.OldestUnsent), 0)
		}
		o.ObserveInt64(unsent, int64(stats.Unsent))
		o.ObserveFloat64(lag, age.Seconds())
		return nil
	}, unsent, lag)
	return err
}

// Run publishes at once and then every interval, until ctx is done.
func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if _, err := r.RunOnce(ctx); err != nil && ctx.Err() == nil {
			r.logger.Warn("relay outbox", "error", err.Error())
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// RunOnce publishes the unsent events in seq order and returns how many it
// sent. A failed send holds back the later events of that project only, until
// its backoff has passed. It also deletes expired sent events, once an hour.
func (r *Relay) RunOnce(ctx context.Context) (int, error) {
	now := model.TruncateTime(r.now())
	sent, err := r.publish(ctx, now)
	return sent, errors.Join(err, r.cleanup(ctx, now))
}

func (r *Relay) publish(ctx context.Context, now time.Time) (int, error) {
	var (
		after    int64
		sent     int
		failures int
		errs     []error
	)
	for {
		rows, err := r.store.UnsentEvents(ctx, after, batchSize)
		if err != nil {
			return sent, errors.Join(append(errs, err)...)
		}
		for _, row := range rows {
			if ctx.Err() != nil || failures >= maxFailures {
				return sent, errors.Join(errs...)
			}
			after = row.Event.Seq
			project := row.Event.ProjectID
			b := r.backoff[project]
			if b.retryAt.After(now) {
				continue
			}
			if err := r.send(ctx, row); err != nil {
				if ctx.Err() != nil {
					return sent, errors.Join(errs...)
				}
				r.sendErrors.Add(ctx, 1)
				failures++
				b.failures++
				b.retryAt = now.Add(delay(b.failures))
				r.backoff[project] = b
				errs = append(errs, fmt.Errorf("send event %d: %w", row.Event.Seq, err))
				continue
			}
			failures = 0
			delete(r.backoff, project)
			// The event is on the queue, so record it even if we are stopping.
			if err := r.store.MarkSent(context.WithoutCancel(ctx), row.Event.Seq, now); err != nil {
				return sent, errors.Join(append(errs, err)...)
			}
			sent++
		}
		if len(rows) < batchSize {
			return sent, errors.Join(errs...)
		}
	}
}

// delay is the backoff after the given number of failures in a row.
func delay(failures int) time.Duration {
	if failures > 6 {
		return maxBackoff
	}
	return min(minBackoff<<(failures-1), maxBackoff)
}

// send publishes one event, in the trace of the request that made the change.
func (r *Relay) send(ctx context.Context, row model.OutboxEvent) (err error) {
	ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": row.Traceparent})
	ctx, span := otel.Tracer(tracerName).Start(ctx, "todo-events publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.message.id", row.Event.EventID)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "send failed")
		}
		span.End()
	}()
	body, err := json.Marshal(row.Event)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	_, err = r.sender.Send(ctx, r.queueURL, sqsx.Message{
		GroupID: row.Event.ProjectID,
		DedupID: row.Event.EventID,
		Body:    string(body),
	})
	return err
}

func (r *Relay) cleanup(ctx context.Context, now time.Time) error {
	if ctx.Err() != nil || now.Before(r.nextCleanup) {
		return nil
	}
	for {
		n, err := r.store.DeleteSent(ctx, now.Add(-Retention), batchSize)
		if err != nil {
			return err
		}
		if n < batchSize {
			r.nextCleanup = now.Add(cleanupInterval)
			return nil
		}
	}
}

// Replay sends the already sent events that the outbox still has again, in seq
// order, and returns how many. It changes nothing in the database. The consumer
// drops the events it already has, so it can run at any time and more than once.
// It stops at the first failure.
func (r *Relay) Replay(ctx context.Context) (int, error) {
	var (
		after int64
		sent  int
	)
	for {
		rows, err := r.store.SentEvents(ctx, after, batchSize)
		if err != nil {
			return sent, err
		}
		for _, row := range rows {
			if err := r.send(ctx, row); err != nil {
				return sent, fmt.Errorf("replay event %d: %w", row.Event.Seq, err)
			}
			after = row.Event.Seq
			sent++
		}
		if len(rows) < batchSize {
			return sent, nil
		}
	}
}

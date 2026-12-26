// Package consumer receives the events from the SQS queue and adds them to the
// activity feed. A message that keeps failing is moved to the dead-letter queue
// by the redrive policy of the queue.
package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqsx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	batchSize     = 10
	defaultWait   = 10 * time.Second
	handleTimeout = 10 * time.Second
	retryBase     = 2 * time.Second
	minBackoff    = time.Second
	maxBackoff    = 30 * time.Second
	depthTimeout  = time.Second

	tracerName = "github.com/Ganesh-Chavhan96/todo-golang/internal/todo/consumer"
)

// Queue is what the consumer needs from *sqsx.Client.
type Queue interface {
	Receive(ctx context.Context, queueURL string, limit int32, wait time.Duration) ([]sqsx.Received, error)
	Delete(ctx context.Context, queueURL, receiptHandle string) error
	ChangeVisibility(ctx context.Context, queueURL, receiptHandle string, timeout time.Duration) error
	Depth(ctx context.Context, queueURL string) (int, error)
}

// Config is what a Consumer needs.
type Config struct {
	Queue      Queue
	QueueURL   string
	Projection model.ActivityProjection
	// DeadLetterURL is the queue whose depth is reported; "" reports none.
	DeadLetterURL string
	Wait          time.Duration // long poll of one receive; 0 means 10 s
	// RetryDelay is how long a message stays hidden after its receive with the
	// given count failed. nil means 2 s doubled for each earlier receive.
	RetryDelay func(receiveCount int) time.Duration
	// Drain ends the handling of received messages when it is done, so that a
	// shutdown is bounded. The messages left over are redelivered. nil means no
	// bound but the 10 s of each message.
	Drain  context.Context
	Logger *slog.Logger // nil means slog.Default()
	Meter  metric.Meter // nil records nothing
}

// Consumer handles the events of the queue.
type Consumer struct {
	cfg      Config
	consumed metric.Int64Counter
	failures metric.Int64Counter
}

// New returns a Consumer, and registers its metrics on the meter.
func New(c Config) (*Consumer, error) {
	switch {
	case c.Queue == nil:
		return nil, errors.New("new consumer: no Queue")
	case c.QueueURL == "":
		return nil, errors.New("new consumer: no QueueURL")
	case c.Projection == nil:
		return nil, errors.New("new consumer: no Projection")
	}
	if c.Wait == 0 {
		c.Wait = defaultWait
	}
	if c.RetryDelay == nil {
		c.RetryDelay = retryDelay
	}
	if c.Drain == nil {
		c.Drain = context.Background()
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	if c.Meter == nil {
		c.Meter = metricnoop.NewMeterProvider().Meter("")
	}
	consumer := &Consumer{cfg: c}
	if err := consumer.register(c.Meter); err != nil {
		return nil, fmt.Errorf("new consumer: %w", err)
	}
	return consumer, nil
}

func (c *Consumer) register(meter metric.Meter) error {
	var err error
	if c.consumed, err = meter.Int64Counter("events_consumed_total",
		metric.WithDescription("Events handled by the consumer, duplicates included.")); err != nil {
		return err
	}
	if c.failures, err = meter.Int64Counter("events_consume_failures_total",
		metric.WithDescription("Failed attempts to handle a message.")); err != nil {
		return err
	}
	// So that the series exist before the first message.
	c.consumed.Add(context.Background(), 0)
	c.failures.Add(context.Background(), 0)

	if c.cfg.DeadLetterURL == "" {
		return nil
	}
	_, err = meter.Int64ObservableGauge("sqs_dlq_messages",
		metric.WithDescription("Messages in the dead-letter queue."),
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			ctx, cancel := context.WithTimeout(ctx, depthTimeout)
			defer cancel()
			n, err := c.cfg.Queue.Depth(ctx, c.cfg.DeadLetterURL)
			if err != nil {
				return err
			}
			o.Observe(int64(n))
			return nil
		}))
	return err
}

func retryDelay(receiveCount int) time.Duration {
	return retryBase << min(max(receiveCount-1, 0), 5)
}

// Run handles messages until ctx is done. Messages already received are handled
// before it returns, unless Config.Drain is done first.
func (c *Consumer) Run(ctx context.Context) {
	backoff := minBackoff
	for ctx.Err() == nil {
		if _, err := c.RunOnce(ctx); err != nil && ctx.Err() == nil {
			c.cfg.Logger.Warn("consume events", "error", err.Error())
			select {
			case <-ctx.Done():
			case <-time.After(backoff):
			}
			backoff = min(2*backoff, maxBackoff)
			continue
		}
		backoff = minBackoff
	}
}

// RunOnce receives one batch and handles it, and returns the number of messages
// received. The error is that of the receive; a message that fails is logged and
// left for redelivery.
func (c *Consumer) RunOnce(ctx context.Context) (int, error) {
	msgs, err := c.cfg.Queue.Receive(ctx, c.cfg.QueueURL, batchSize, c.cfg.Wait)
	if err != nil {
		return 0, err
	}
	for _, m := range msgs {
		if c.cfg.Drain.Err() != nil {
			break
		}
		c.process(m) //nolint:contextcheck // m.Ctx is its context
	}
	return len(msgs), nil
}

func (c *Consumer) process(m sqsx.Received) {
	// m.Ctx is canceled with the poll loop, but a received message is finished.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(m.Ctx), handleTimeout)
	defer cancel()
	defer context.AfterFunc(c.cfg.Drain, cancel)()
	ctx, span := otel.Tracer(tracerName).Start(ctx, "todo-events process",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "aws_sqs")))
	defer span.End()

	if err := c.handle(ctx, m.Body); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "handling failed")
		c.failures.Add(ctx, 1)
		c.cfg.Logger.Warn("handle event", "message_id", m.MessageID,
			"receive_count", m.ReceiveCount, "error", err.Error())
		if err := c.cfg.Queue.ChangeVisibility(ctx, c.cfg.QueueURL, m.ReceiptHandle,
			c.cfg.RetryDelay(m.ReceiveCount)); err != nil {
			c.cfg.Logger.Warn("delay redelivery", "message_id", m.MessageID, "error", err.Error())
		}
		return
	}
	c.consumed.Add(ctx, 1)
	// If this fails, the message comes again and is a no-op.
	if err := c.cfg.Queue.Delete(ctx, c.cfg.QueueURL, m.ReceiptHandle); err != nil {
		c.cfg.Logger.Warn("delete message", "message_id", m.MessageID, "error", err.Error())
	}
}

func (c *Consumer) handle(ctx context.Context, body string) error {
	var e model.Event
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		return fmt.Errorf("decode envelope: %w", err)
	}
	if e.EventID == "" || e.ProjectID == "" || e.Type == "" || e.ActorID == "" || e.Seq <= 0 {
		return errors.New("envelope: a required field is missing")
	}
	if e.Version != 1 {
		return fmt.Errorf("envelope: unsupported version %d", e.Version)
	}
	if !strings.HasPrefix(string(e.Data), "{") {
		return errors.New("envelope: data is not an object")
	}
	return c.cfg.Projection.AddActivity(ctx, e)
}

//go:build integration

package consumer

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqsx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/relay"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

// newQueue creates a FIFO queue for one test. With deadLetterURL, a message
// moves there after 2 receives.
func newQueue(t *testing.T, c *sqsx.Client, deadLetterURL string) string {
	t.Helper()
	attrs := map[string]string{"FifoQueue": "true"}
	if deadLetterURL != "" {
		out, err := c.SQS().GetQueueAttributes(t.Context(), &sqs.GetQueueAttributesInput{
			QueueUrl:       aws.String(deadLetterURL),
			AttributeNames: []types.QueueAttributeName{types.QueueAttributeNameQueueArn},
		})
		if err != nil {
			t.Fatal(err)
		}
		policy, err := json.Marshal(map[string]string{
			"deadLetterTargetArn": out.Attributes["QueueArn"], "maxReceiveCount": "2",
		})
		if err != nil {
			t.Fatal(err)
		}
		attrs["RedrivePolicy"] = string(policy)
	}
	out, err := c.SQS().CreateQueue(t.Context(), &sqs.CreateQueueInput{
		QueueName: aws.String("test-" + rand.Text() + ".fifo"), Attributes: attrs,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.SQS().DeleteQueue(context.Background(),
			&sqs.DeleteQueueInput{QueueUrl: out.QueueUrl}); err != nil {
			t.Error(err)
		}
	})
	return aws.ToString(out.QueueUrl)
}

// drain runs the consumer until done reports true.
func drain(t *testing.T, c *Consumer, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !done(); {
		if _, err := c.RunOnce(t.Context()); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}

func TestPipeline(t *testing.T) {
	ctx := t.Context()
	client, err := sqsx.New(ctx, sqsx.Options{
		Endpoint: cmp.Or(os.Getenv("AWS_ENDPOINT_URL_SQS"), "http://localhost:9324"),
	})
	if err != nil {
		t.Fatal(err)
	}
	deadURL := newQueue(t, client, "")
	queueURL := newQueue(t, client, deadURL)

	db, err := sqlitex.Open(ctx, filepath.Join(t.TempDir(), "todo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlitex.Migrate(ctx, db.Write, migrations.FS); err != nil {
		t.Fatal(err)
	}
	st := store.New(db)
	now := model.TruncateTime(time.Now())
	if err := st.CreateProject(ctx, model.Project{
		ID: "p1", OwnerID: "owner", Name: "Go", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	rl, err := relay.New(relay.Config{Store: st, Sender: client, QueueURL: queueURL})
	if err != nil {
		t.Fatal(err)
	}
	cons, err := New(Config{
		Queue: client, QueueURL: queueURL, DeadLetterURL: deadURL, Projection: st,
		Wait: time.Second, RetryDelay: func(int) time.Duration { return 0 },
	})
	if err != nil {
		t.Fatal(err)
	}
	feed := func() []model.Event {
		events, err := st.ListActivity(ctx, "p1", nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		return events
	}

	// Outbox to queue to feed.
	if n, err := rl.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("relay = %d, %v", n, err)
	}
	drain(t, cons, func() bool { return len(feed()) == 1 })
	if e := feed()[0]; e.Type != "ProjectCreated" || e.ActorID != "owner" {
		t.Errorf("activity = %+v", e)
	}

	// A replay after the feed was lost rebuilds it, and a second one changes
	// nothing. The queue would drop the same ID for 5 minutes, so purging it
	// isn't needed for the second.
	if _, err := db.Write.ExecContext(ctx, `DELETE FROM activity`); err != nil {
		t.Fatal(err)
	}
	replayURL := newQueue(t, client, "")
	replayer, err := relay.New(relay.Config{Store: st, Sender: client, QueueURL: replayURL})
	if err != nil {
		t.Fatal(err)
	}
	replayCons, err := New(Config{Queue: client, QueueURL: replayURL, Projection: st, Wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if n, err := replayer.Replay(ctx); err != nil || n != 1 {
			t.Fatalf("replay = %d, %v", n, err)
		}
		drain(t, replayCons, func() bool { return len(feed()) == 1 })
	}

	// A poison message ends up in the dead-letter queue.
	if _, err := client.Send(ctx, queueURL, sqsx.Message{GroupID: "p1", DedupID: "poison", Body: "not json"}); err != nil {
		t.Fatal(err)
	}
	drain(t, cons, func() bool {
		n, err := client.Depth(ctx, deadURL)
		if err != nil {
			t.Fatal(err)
		}
		return n == 1
	})
	if len(feed()) != 1 {
		t.Errorf("feed has %d events", len(feed()))
	}
}

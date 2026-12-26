// Package sqsx sends and receives messages on SQS FIFO queues, and carries the
// trace context across them in message attributes.
package sqsx

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/otel"
)

const (
	// maxAttributes is the number of message attributes that SQS and ElasticMQ
	// accept on one message.
	maxAttributes = 10

	maxReceive    = 10
	maxWait       = 20 * time.Second
	maxVisibility = 12 * time.Hour
)

// Options configures a Client.
type Options struct {
	// Endpoint is the URL of the SQS server, normally the value of
	// AWS_ENDPOINT_URL_SQS. It is required, and overrides any endpoint that the
	// SDK would find itself.
	Endpoint string
	// Region overrides the region of the SDK configuration when it is set.
	Region string
}

// Client is an SQS client for one endpoint. It is safe for concurrent use.
type Client struct {
	sqs *sqs.Client
}

// New builds a client. The region and credentials come from the default SDK
// configuration (environment variables, shared files and so on). New doesn't
// contact the server; use Ping for that.
func New(ctx context.Context, opts Options) (*Client, error) {
	if opts.Endpoint == "" {
		return nil, errors.New("create sqs client: empty endpoint")
	}
	var loadOpts []func(*config.LoadOptions) error
	if opts.Region != "" {
		loadOpts = append(loadOpts, config.WithRegion(opts.Region))
	}
	cfg, err := config.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return nil, fmt.Errorf("create sqs client: load aws config: %w", err)
	}
	return &Client{sqs: sqs.NewFromConfig(cfg, func(o *sqs.Options) {
		o.BaseEndpoint = aws.String(opts.Endpoint)
	})}, nil
}

// SQS returns the underlying SDK client, for operations that Client lacks.
func (c *Client) SQS() *sqs.Client { return c.sqs }

// Message is a message to send to a FIFO queue.
type Message struct {
	// GroupID orders the message: messages of one group are delivered in the
	// order they were sent. Required.
	GroupID string
	// DedupID identifies the message: the queue drops another message with the
	// same ID for 5 minutes. Required.
	DedupID string
	// Body is the content of the message. Required.
	Body string
	// Attributes are sent as String message attributes. Values must not be
	// empty.
	Attributes map[string]string
}

// Send sends m to the queue and returns the ID that the server gave it.
//
// The global propagator adds the trace context of ctx to the message
// attributes, replacing attributes of the same name. User and trace attributes
// together must not exceed 10.
func (c *Client) Send(ctx context.Context, queueURL string, m Message) (string, error) {
	attrs, err := messageAttributes(ctx, m)
	if err != nil {
		return "", fmt.Errorf("send message to %s: %w", queueURL, err)
	}
	out, err := c.sqs.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:               aws.String(queueURL),
		MessageBody:            aws.String(m.Body),
		MessageGroupId:         aws.String(m.GroupID),
		MessageDeduplicationId: aws.String(m.DedupID),
		MessageAttributes:      attrs,
	})
	if err != nil {
		return "", fmt.Errorf("send message to %s: %w", queueURL, err)
	}
	return aws.ToString(out.MessageId), nil
}

// messageAttributes validates m and returns its attributes with the trace
// context of ctx.
func messageAttributes(ctx context.Context, m Message) (map[string]types.MessageAttributeValue, error) {
	switch {
	case m.GroupID == "":
		return nil, errors.New("empty group id")
	case m.DedupID == "":
		return nil, errors.New("empty deduplication id")
	case m.Body == "":
		return nil, errors.New("empty body")
	}
	attrs := AttributeCarrier{}
	for name, value := range m.Attributes {
		if value == "" {
			return nil, fmt.Errorf("attribute %q is empty", name)
		}
		attrs.Set(name, value)
	}
	otel.GetTextMapPropagator().Inject(ctx, attrs)
	if len(attrs) > maxAttributes {
		return nil, fmt.Errorf("%d message attributes including trace context, the limit is %d",
			len(attrs), maxAttributes)
	}
	return attrs, nil
}

// Received is a message taken from a queue. It stays hidden from other
// receivers until its visibility timeout ends, so Delete it once handled.
type Received struct {
	Body          string
	ReceiptHandle string // identifies this receipt to Delete and ChangeVisibility
	MessageID     string
	GroupID       string
	// ReceiveCount is how many times the message has been received, this time
	// included.
	ReceiveCount int
	// Attributes holds the message attributes that have a string value,
	// including those of the trace context.
	Attributes map[string]string
	// Ctx is the context of the Receive call plus the trace context of the
	// sender. Use it to handle the message. It is canceled with the context of
	// Receive, so a consumer that finishes its messages on shutdown needs
	// context.WithoutCancel(Ctx) with a timeout of its own.
	Ctx context.Context
}

// Receive takes up to limit messages (1 to 10) from the queue. It waits up to
// wait (whole seconds, at most 20 s) for one to arrive, and returns no messages
// and no error if none does. A wait of 0 leaves the choice to the queue's own
// setting.
func (c *Client) Receive(ctx context.Context, queueURL string, limit int32, wait time.Duration) ([]Received, error) {
	if limit < 1 || limit > maxReceive {
		return nil, fmt.Errorf("receive from %s: limit %d is not from 1 to %d", queueURL, limit, maxReceive)
	}
	waitSeconds, err := seconds(wait, maxWait)
	if err != nil {
		return nil, fmt.Errorf("receive from %s: wait %w", queueURL, err)
	}
	out, err := c.sqs.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(queueURL),
		MaxNumberOfMessages: limit,
		WaitTimeSeconds:     waitSeconds,
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{
			types.MessageSystemAttributeNameApproximateReceiveCount,
			types.MessageSystemAttributeNameMessageGroupId,
		},
		MessageAttributeNames: []string{"All"},
	})
	if err != nil {
		return nil, fmt.Errorf("receive from %s: %w", queueURL, err)
	}
	var msgs []Received
	for _, m := range out.Messages {
		msgs = append(msgs, received(ctx, m))
	}
	return msgs, nil
}

func received(ctx context.Context, m types.Message) Received {
	// The count stays 0 if the server didn't report it. Failing here would hide
	// messages that were already taken from the queue.
	count, _ := strconv.Atoi(m.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)])

	attrs := make(map[string]string, len(m.MessageAttributes))
	for name, value := range m.MessageAttributes {
		if value.StringValue != nil {
			attrs[name] = *value.StringValue
		}
	}
	return Received{
		Body:          aws.ToString(m.Body),
		ReceiptHandle: aws.ToString(m.ReceiptHandle),
		MessageID:     aws.ToString(m.MessageId),
		GroupID:       m.Attributes[string(types.MessageSystemAttributeNameMessageGroupId)],
		ReceiveCount:  count,
		Attributes:    attrs,
		Ctx:           otel.GetTextMapPropagator().Extract(ctx, AttributeCarrier(m.MessageAttributes)),
	}
}

// Delete removes a received message from the queue.
func (c *Client) Delete(ctx context.Context, queueURL, receiptHandle string) error {
	_, err := c.sqs.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(queueURL),
		ReceiptHandle: aws.String(receiptHandle),
	})
	if err != nil {
		return fmt.Errorf("delete message from %s: %w", queueURL, err)
	}
	return nil
}

// ChangeVisibility hides a received message for timeout (whole seconds, at most
// 12 h) from now. A timeout of 0 makes it available again at once.
func (c *Client) ChangeVisibility(ctx context.Context, queueURL, receiptHandle string, timeout time.Duration) error {
	timeoutSeconds, err := seconds(timeout, maxVisibility)
	if err != nil {
		return fmt.Errorf("change visibility on %s: timeout %w", queueURL, err)
	}
	_, err = c.sqs.ChangeMessageVisibility(ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(queueURL),
		ReceiptHandle:     aws.String(receiptHandle),
		VisibilityTimeout: timeoutSeconds,
	})
	if err != nil {
		return fmt.Errorf("change visibility on %s: %w", queueURL, err)
	}
	return nil
}

// Ping checks that the server answers and the queue exists.
func (c *Client) Ping(ctx context.Context, queueURL string) error {
	_, err := c.sqs.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: []types.QueueAttributeName{types.QueueAttributeNameQueueArn},
	})
	if err != nil {
		return fmt.Errorf("ping queue %s: %w", queueURL, err)
	}
	return nil
}

// QueueURL returns the URL of the queue with the given name.
func (c *Client) QueueURL(ctx context.Context, name string) (string, error) {
	out, err := c.sqs.GetQueueUrl(ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(name)})
	if err != nil {
		return "", fmt.Errorf("get url of queue %s: %w", name, err)
	}
	return aws.ToString(out.QueueUrl), nil
}

// seconds converts d to the whole seconds of the SQS API. Rounding would turn a
// short duration into 0, which means something else, so fractions are rejected.
func seconds(d, limit time.Duration) (int32, error) {
	if d < 0 || d > limit || d%time.Second != 0 {
		return 0, fmt.Errorf("%s is not a whole number of seconds from 0 to %s", d, limit)
	}
	return int32(d / time.Second), nil //nolint:gosec // at most limit, which fits
}

// Depth returns the approximate number of messages in the queue, those that are
// received and not yet deleted included.
func (c *Client) Depth(ctx context.Context, queueURL string) (int, error) {
	names := []types.QueueAttributeName{
		types.QueueAttributeNameApproximateNumberOfMessages,
		types.QueueAttributeNameApproximateNumberOfMessagesNotVisible,
	}
	out, err := c.sqs.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: names,
	})
	if err != nil {
		return 0, fmt.Errorf("depth of queue %s: %w", queueURL, err)
	}
	total := 0
	for _, name := range names {
		n, err := strconv.Atoi(out.Attributes[string(name)])
		if err != nil {
			return 0, fmt.Errorf("depth of queue %s: attribute %s: %w", queueURL, name, err)
		}
		total += n
	}
	return total, nil
}

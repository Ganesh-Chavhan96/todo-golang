package sqsx

import (
	"maps"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/otel/propagation"
)

// stringType is the data type of the message attributes that this package
// writes.
const stringType = "String"

// AttributeCarrier lets a propagator read and write trace context in the
// message attributes of an SQS message. Set needs a non-nil map.
type AttributeCarrier map[string]types.MessageAttributeValue

var _ propagation.TextMapCarrier = AttributeCarrier(nil)

// Get returns the string value of the attribute, or "" if there is none.
func (c AttributeCarrier) Get(key string) string {
	return aws.ToString(c[key].StringValue)
}

// Set stores value as a String attribute. SQS rejects empty values, so an empty
// value stores nothing.
func (c AttributeCarrier) Set(key, value string) {
	if value == "" {
		return
	}
	c[key] = types.MessageAttributeValue{
		DataType:    aws.String(stringType),
		StringValue: aws.String(value),
	}
}

// Keys returns the names of the attributes, in no particular order.
func (c AttributeCarrier) Keys() []string {
	return slices.Collect(maps.Keys(c))
}

package otel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

func TestExportsTraces(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		exported bool
	}{
		{"unset", nil, false},
		{"endpoint", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://c:4317"}, true},
		{"traces endpoint", map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://c:4317"}, true},
		{"sdk disabled", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://c:4317", "OTEL_SDK_DISABLED": "TRUE"}, false},
		{"exporter none", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://c:4317", "OTEL_TRACES_EXPORTER": "none"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, name := range []string{
				"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
				"OTEL_SDK_DISABLED", "OTEL_TRACES_EXPORTER",
			} {
				t.Setenv(name, tt.env[name])
			}
			if got := exportsTraces(); got != tt.exported {
				t.Errorf("exportsTraces() = %v, want %v", got, tt.exported)
			}
		})
	}
}

func TestSetup(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	ctx := context.Background()
	tel, err := Setup(ctx, Options{Service: "todo", Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tel.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()

	_, span := otel.Tracer("test").Start(ctx, "op")
	span.End()
	if sc := span.SpanContext(); !sc.IsValid() || sc.IsSampled() {
		t.Errorf("span context = %+v, want valid and not sampled", sc)
	}
	carrier := map[string]string{}
	otel.GetTextMapPropagator().Inject(trace.ContextWithSpanContext(ctx, span.SpanContext()), mapCarrier(carrier))
	if carrier["traceparent"] == "" {
		t.Errorf("no traceparent in %v", carrier)
	}

	counter, err := tel.Meter().Int64Counter("ratelimit_fail_open_total")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(ctx, 1)

	rec := httptest.NewRecorder()
	tel.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{"\nratelimit_fail_open_total 1\n", "go_goroutines "} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics do not contain %q", want)
		}
	}
	for _, unwanted := range []string{"target_info", "otel_scope"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("metrics contain %q", unwanted)
		}
	}
}

type mapCarrier map[string]string

func (c mapCarrier) Get(k string) string { return c[k] }
func (c mapCarrier) Set(k, v string)     { c[k] = v }
func (c mapCarrier) Keys() []string      { return nil }

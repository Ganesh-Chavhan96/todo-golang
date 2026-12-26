package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/baggage"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestTraceDoesNotTrustTheClient(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	const inbound = "4bf92f3577b34da6a3ce929d0e0e4736"
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	var members int
	handler := Trace(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		members = baggage.FromContext(r.Context()).Len()
	}))

	for name, tc := range map[string]struct{ remote, forwarded, client, peer string }{
		"spoofed header":   {"192.0.2.77:1234", "203.0.113.9", "192.0.2.0", "192.0.2.0"},
		"trusted proxy":    {"10.1.2.3:1234", "203.0.113.9", "203.0.113.0", "10.1.2.0"},
		"IPv6 peer masked": {"[2001:db8:1:2::3]:1234", "", "2001:db8:1::", "2001:db8:1::"},
	} {
		recorder.Reset()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tc.remote
		r.Header.Set("X-Forwarded-For", tc.forwarded)
		r.Header.Set("traceparent", "00-"+inbound+"-00f067aa0ba902b7-01")
		r.Header.Set("baggage", "user=mallory")
		handler.ServeHTTP(httptest.NewRecorder(), r)

		spans := recorder.Ended()
		if len(spans) != 1 {
			t.Fatalf("%s: %d spans", name, len(spans))
		}
		got := map[string]string{}
		for _, a := range spans[0].Attributes() {
			got[string(a.Key)] = a.Value.String()
		}
		if got["client.address"] != tc.client || got["network.peer.address"] != tc.peer {
			t.Errorf("%s: client %q peer %q", name, got["client.address"], got["network.peer.address"])
		}
		links := spans[0].Links()
		if spans[0].SpanContext().TraceID().String() == inbound || len(links) != 1 ||
			links[0].SpanContext.TraceID().String() != inbound {
			t.Errorf("%s: the inbound trace was continued, or isn't linked", name)
		}
		if members != 0 {
			t.Errorf("%s: %d baggage members", name, members)
		}
	}
}

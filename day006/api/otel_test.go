package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// 送り先の代わりにメモリへspanをためるTracerProviderに差し替える（テストの終わりに元へ戻す）
func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})
	return sr
}

// ミドルウェアが r.WithContext でリクエストをコピーしても、span名とhttp.routeにルートが付くこと
func TestSpanNameHasRoute(t *testing.T) {
	sr := recordSpans(t)
	h := newHandler(NewMemoryStore())

	for _, tc := range []struct{ method, path, wantName, wantRoute string }{
		{"GET", "/api/links", "GET /api/links", "/api/links"},
		{"DELETE", "/api/links/abc123", "DELETE /api/links/{code}", "/api/links/{code}"},
		{"GET", "/abc123", "GET /{code}", "/{code}"},
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, tc.path, nil))
		spans := sr.Ended()
		s := spans[len(spans)-1]
		if s.Name() != tc.wantName {
			t.Errorf("%s %s: span name = %q, want %q", tc.method, tc.path, s.Name(), tc.wantName)
		}
		if !hasAttr(s.Attributes(), "http.route", tc.wantRoute) {
			t.Errorf("%s %s: http.route missing or not %q: %v", tc.method, tc.path, tc.wantRoute, s.Attributes())
		}
	}
}

// 前段（nginx）から traceparent が来たら、そのトレースの続きとしてspanを作ること
func TestSpanContinuesIncomingTrace(t *testing.T) {
	sr := recordSpans(t)
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest("GET", "/api/links", nil)
	req.Header.Set("traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")

	newHandler(NewMemoryStore()).ServeHTTP(httptest.NewRecorder(), req)

	s := sr.Ended()[0]
	if got := s.SpanContext().TraceID().String(); got != traceID {
		t.Errorf("trace id = %s, want %s (continued from traceparent)", got, traceID)
	}
	if got := s.Parent().SpanID().String(); got != "00f067aa0ba902b7" {
		t.Errorf("parent span id = %s, want 00f067aa0ba902b7", got)
	}
}

func hasAttr(attrs []attribute.KeyValue, key, want string) bool {
	for _, a := range attrs {
		if string(a.Key) == key {
			return a.Value.AsString() == want
		}
	}
	return false
}

// ルートに当たらない（404）リクエストでも落ちないこと（withRouteを通らないのでspan名はメソッドだけ）
func TestSpanForUnmatchedRoute(t *testing.T) {
	sr := recordSpans(t)
	rec := httptest.NewRecorder()
	newHandler(NewMemoryStore()).ServeHTTP(rec, httptest.NewRequest("GET", "/a/b/c", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if name := sr.Ended()[0].Name(); strings.Contains(name, "/") {
		t.Errorf("span name = %q, want method only (no route matched)", name)
	}
}

// リクエストのログ（stdoutのJSON）に、そのリクエストのspanと同じ trace_id・span_id が付くこと
func TestRequestLogHasTraceID(t *testing.T) {
	sr := recordSpans(t)
	logs := captureLogs(t)

	newHandler(NewMemoryStore()).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/links", nil))

	span := sr.Ended()[0].SpanContext()
	var found bool
	for _, l := range logs() {
		if l["msg"] != "request" {
			continue
		}
		found = true
		if l["trace_id"] != span.TraceID().String() || l["span_id"] != span.SpanID().String() {
			t.Errorf("trace_id/span_id = %v/%v, want %s/%s", l["trace_id"], l["span_id"], span.TraceID(), span.SpanID())
		}
	}
	if !found {
		t.Fatal("request log line not found")
	}
}

// メトリクスのラベルに、リクエストのHostヘッダーが入らないこと（外から時系列を増やされないように）
func TestMetricsIgnoreHostHeader(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(prev) })

	h := newHandler(NewMemoryStore()) // otelhttpはNewHandlerの時点のMeterProviderを使うので、差し替えた後に作る
	for _, host := range []string{"evil1.example", "evil2.example:1234"} {
		req := httptest.NewRequest("GET", "/api/links", nil)
		req.Host = host
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			hist, ok := m.Data.(metricdata.Histogram[float64])
			if m.Name != "http.server.request.duration" || !ok {
				continue
			}
			if len(hist.DataPoints) != 1 {
				t.Fatalf("data points = %d, want 1 (Host must not split series)", len(hist.DataPoints))
			}
			attrs := hist.DataPoints[0].Attributes
			if v, _ := attrs.Value("server.address"); v.AsString() != "api" {
				t.Errorf("server.address = %q, want api", v.AsString())
			}
			if v, _ := attrs.Value("http.route"); v.AsString() != "/api/links" {
				t.Errorf("http.route = %q, want /api/links", v.AsString())
			}
			return
		}
	}
	t.Fatal("http.server.request.duration not recorded")
}

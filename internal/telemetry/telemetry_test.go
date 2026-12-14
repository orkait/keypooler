package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

const (
	callerTrace  = "4bf92f3577b34da6a3ce929d0e0e4736"
	callerParent = "00-" + callerTrace + "-00f067aa0ba902b7-01"
	routeDraw    = "GET /key"
	pathDraw     = "/key"
	spanParent   = "parent"
	spanChild    = "child"
)

func TestHandlerTimesCallsAndSkipsTheProbe(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	previousTracer, previousPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(previousTracer)
		otel.SetTextMapPropagator(previousPropagator)
	})
	mux := http.NewServeMux()
	mux.HandleFunc(routeDraw, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET "+probePath, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := Handler(mux)
	for _, target := range []string{probePath, pathDraw} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		req.Header.Set("traceparent", callerParent)
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("%d spans, want 1 (the probe untimed)", len(ended))
	}
	if ended[0].Name() != routeDraw || ended[0].SpanContext().TraceID().String() != callerTrace {
		t.Fatalf("span %q in trace %s, want %q in the caller's %s", ended[0].Name(), ended[0].SpanContext().TraceID(), routeDraw, callerTrace)
	}
}

func TestSamplerDropsCallsNothingAskedFor(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		parent   trace.SpanKind
		child    trace.SpanKind
		recorded []string
	}{
		{name: "a balance read outside any request", child: trace.SpanKindClient},
		{name: "a query under a request", parent: trace.SpanKindServer, child: trace.SpanKindClient, recorded: []string{spanChild, spanParent}},
		{name: "a request with no caller", child: trace.SpanKindServer, recorded: []string{spanChild}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			recorder := tracetest.NewSpanRecorder()
			tracer := sdktrace.NewTracerProvider(sdktrace.WithSampler(asked(1)), sdktrace.WithSpanProcessor(recorder)).Tracer(scope)
			ctx, parent := t.Context(), trace.SpanFromContext(t.Context())
			if tc.parent != trace.SpanKindUnspecified {
				ctx, parent = tracer.Start(ctx, spanParent, trace.WithSpanKind(tc.parent))
			}
			_, child := tracer.Start(ctx, spanChild, trace.WithSpanKind(tc.child))
			child.End()
			parent.End()
			names := make([]string, 0, len(recorder.Ended()))
			for _, span := range recorder.Ended() {
				names = append(names, span.Name())
			}
			if !slices.Equal(names, tc.recorded) {
				t.Fatalf("recorded %v, want %v", names, tc.recorded)
			}
		})
	}
}

type kept struct {
	records []sdklog.Record
}

func (k *kept) OnEmit(_ context.Context, record *sdklog.Record) error {
	k.records = append(k.records, record.Clone())
	return nil
}

func (k *kept) Enabled(context.Context, sdklog.EnabledParameters) bool { return true }
func (k *kept) Shutdown(context.Context) error                         { return nil }
func (k *kept) ForceFlush(context.Context) error                       { return nil }

func TestALogLineBecomesARecordWithItsLevelAndFields(t *testing.T) {
	t.Parallel()
	store := &kept{}
	writer := (&Telemetry{logs: sdklog.NewLoggerProvider(sdklog.WithProcessor(store))}).Writer()
	if _, err := writer.Write([]byte(`{"level":"error","tier":"tavily","message":"balance read failed"}`)); err != nil {
		t.Fatal(err)
	}
	if len(store.records) != 1 {
		t.Fatalf("%d records, want 1", len(store.records))
	}
	record := store.records[0]
	if record.Severity() != log.SeverityError || record.Body().AsString() != "balance read failed" {
		t.Fatalf("record %v %q, want ERROR \"balance read failed\"", record.Severity(), record.Body().AsString())
	}
	fields := map[string]string{}
	record.WalkAttributes(func(kv attribute.KeyValue) bool {
		fields[string(kv.Key)] = kv.Value.AsString()
		return true
	})
	if fields["tier"] != "tavily" {
		t.Fatalf("attributes %v, want tier=tavily", fields)
	}
}

func TestALogLineUnderARequestJoinsItsTrace(t *testing.T) {
	t.Parallel()
	_, request := sdktrace.NewTracerProvider().Tracer(scope).Start(t.Context(), routeDraw)
	defer request.End()
	cases := map[string]struct {
		ctx  context.Context
		want trace.TraceID
	}{
		"logged under a request":   {ctx: trace.ContextWithSpan(t.Context(), request), want: request.SpanContext().TraceID()},
		"logged outside a request": {ctx: t.Context()},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := &kept{}
			writer := (&Telemetry{logs: sdklog.NewLoggerProvider(sdklog.WithProcessor(store))}).Writer()
			logger := zerolog.New(writer).Hook(Traced{})
			logger.Warn().Ctx(c.ctx).Msg("unauthorized /key access attempt")
			if len(store.records) != 1 {
				t.Fatalf("%d records, want 1", len(store.records))
			}
			if got := store.records[0].TraceID(); got != c.want {
				t.Fatalf("trace %v, want %v", got, c.want)
			}
			store.records[0].WalkAttributes(func(kv attribute.KeyValue) bool {
				if kv.Key == fieldTrace || kv.Key == fieldSpan {
					t.Fatalf("attribute %s kept, want it carried as the record's trace", kv.Key)
				}
				return true
			})
		})
	}
}

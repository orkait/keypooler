package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

const keyCallerProject = attribute.Key("orkait.caller.project")

func TestAnAuthorisedCallNamesItsCallerOnItsSpan(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		header string
		active bool
		named  string
	}{
		"a consumer":    {header: bearer(consumerToken), active: true, named: "ai-gateway"},
		"the admin":     {header: bearer(adminToken), named: adminConsumerID},
		"a refused one": {header: bearer(consumerToken)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recorder := tracetest.NewSpanRecorder()
			ctx, span := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer(name).Start(t.Context(), name)
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/key?feature=chat", nil)
			r.Header.Set(headerAuthorization, c.header)
			authServer(&consumerDB{active: c.active}).resolveKeyCaller(httptest.NewRecorder(), r)
			span.End()
			attrs := attribute.NewSet(recorder.Ended()[0].Attributes()...)
			got, present := attrs.Value(keyCallerProject)
			if got.AsString() != c.named || present != (c.named != "") {
				t.Fatalf("caller %q (present %t), want %q", got.AsString(), present, c.named)
			}
		})
	}
}

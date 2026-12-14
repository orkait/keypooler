package telemetry

import (
	"context"
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const (
	schemaVersion = "1"
	operation     = "keypooler"
	probePath     = "/health"

	keyEnvironment   = attribute.Key("deployment.environment")
	keySchemaVersion = attribute.Key("orkait.schema.version")
	keyCaller        = attribute.Key("orkait.caller.project")
)

func Handler(next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, operation, otelhttp.WithFilter(timed), otelhttp.WithSpanNameFormatter(routed))
}

func timed(r *http.Request) bool {
	return r.URL.Path != probePath
}

func routed(_ string, r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return r.Method
}

func Caller(ctx context.Context, name string) {
	trace.SpanFromContext(ctx).SetAttributes(keyCaller.String(name))
}

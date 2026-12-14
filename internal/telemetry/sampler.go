package telemetry

import (
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const samplerDescription = "drops client spans outside any request, else parent-based ratio"

type parented struct {
	sampled sdktrace.Sampler
}

func asked(ratio float64) parented {
	return parented{sampled: sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))}
}

func (p parented) ShouldSample(params sdktrace.SamplingParameters) sdktrace.SamplingResult {
	parent := trace.SpanContextFromContext(params.ParentContext)
	if params.Kind == trace.SpanKindClient && !parent.IsValid() {
		return sdktrace.SamplingResult{Decision: sdktrace.Drop, Tracestate: parent.TraceState()}
	}
	return p.sampled.ShouldSample(params)
}

func (p parented) Description() string {
	return samplerDescription
}

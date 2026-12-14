package telemetry

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"

	"github.com/orkait/keypooler/internal/config"
)

const (
	Service   = "keypooler"
	namespace = "orkait"
	scope     = "github.com/orkait/keypooler"
)

type Telemetry struct {
	logs  *sdklog.LoggerProvider
	stops []func(context.Context) error
	flush time.Duration
}

func Start(ctx context.Context, cfg config.Telemetry) (*Telemetry, error) {
	t := &Telemetry{flush: cfg.FlushTimeout}
	if cfg.Endpoint == "" {
		return t, nil
	}
	res, err := resource.New(ctx, resource.WithAttributes(
		semconv.ServiceName(Service), semconv.ServiceNamespace(namespace), semconv.ServiceVersion(cfg.Revision),
		keyEnvironment.String(cfg.Environment), keySchemaVersion.String(schemaVersion),
	))
	if err != nil {
		return t, err
	}
	spans, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpointURL(cfg.Endpoint))
	if err != nil {
		return t, err
	}
	points, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithEndpointURL(cfg.Endpoint))
	if err != nil {
		return t, err
	}
	records, err := otlploggrpc.New(ctx, otlploggrpc.WithEndpointURL(cfg.Endpoint))
	if err != nil {
		return t, err
	}
	tracer := sdktrace.NewTracerProvider(sdktrace.WithResource(res), sdktrace.WithBatcher(spans), sdktrace.WithSampler(asked(cfg.SampleRatio)))
	meter := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(points)))
	t.logs = sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewBatchProcessor(records)))
	otel.SetTracerProvider(tracer)
	otel.SetMeterProvider(meter)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.stops = []func(context.Context) error{tracer.Shutdown, meter.Shutdown, t.logs.Shutdown}
	return t, runtime.Start(runtime.WithMeterProvider(meter))
}

func (t *Telemetry) Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, t.flush)
	defer cancel()
	stopped := make([]error, 0, len(t.stops))
	for _, stop := range t.stops {
		stopped = append(stopped, stop(ctx))
	}
	return errors.Join(stopped...)
}

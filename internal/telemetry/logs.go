package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/trace"
)

const (
	fieldLevel   = "level"
	fieldMessage = "message"
	fieldTime    = "time"
	fieldTrace   = "trace_id"
	fieldSpan    = "span_id"
)

var carried = map[string]bool{fieldLevel: true, fieldMessage: true, fieldTime: true, fieldTrace: true, fieldSpan: true}

type Traced struct{}

func (Traced) Run(e *zerolog.Event, _ zerolog.Level, _ string) {
	span := trace.SpanContextFromContext(e.GetCtx())
	if span.IsValid() {
		e.Str(fieldTrace, span.TraceID().String()).Str(fieldSpan, span.SpanID().String())
	}
}

var severities = map[string]log.Severity{
	"trace": log.SeverityTrace,
	"debug": log.SeverityDebug,
	"info":  log.SeverityInfo,
	"warn":  log.SeverityWarn,
	"error": log.SeverityError,
	"fatal": log.SeverityFatal,
	"panic": log.SeverityFatal,
}

type exported struct {
	logger log.Logger
}

func (t *Telemetry) Writer() io.Writer {
	if t.logs == nil {
		return io.Discard
	}
	return exported{logger: t.logs.Logger(scope)}
}

func (e exported) Write(line []byte) (int, error) {
	var fields map[string]any
	if err := json.Unmarshal(line, &fields); err != nil {
		return len(line), nil
	}
	var record log.Record
	record.SetTimestamp(time.Now())
	level, _ := fields[fieldLevel].(string)
	record.SetSeverity(severities[level])
	record.SetSeverityText(level)
	message, _ := fields[fieldMessage].(string)
	record.SetBody(attribute.StringValue(message))
	for key, value := range fields {
		if carried[key] {
			continue
		}
		record.AddAttributes(attributeOf(key, value))
	}
	e.logger.Emit(trace.ContextWithSpanContext(context.Background(), spanOf(fields)), record)
	return len(line), nil
}

func spanOf(fields map[string]any) trace.SpanContext {
	traceHex, _ := fields[fieldTrace].(string)
	spanHex, _ := fields[fieldSpan].(string)
	traceID, err := trace.TraceIDFromHex(traceHex)
	if err != nil {
		return trace.SpanContext{}
	}
	spanID, err := trace.SpanIDFromHex(spanHex)
	if err != nil {
		return trace.SpanContext{}
	}
	return trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: spanID, TraceFlags: trace.FlagsSampled})
}

func attributeOf(key string, value any) attribute.KeyValue {
	switch v := value.(type) {
	case string:
		return attribute.String(key, v)
	case float64:
		return attribute.Float64(key, v)
	case bool:
		return attribute.Bool(key, v)
	default:
		return attribute.String(key, fmt.Sprint(v))
	}
}

package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
)

const (
	fieldLevel   = "level"
	fieldMessage = "message"
	fieldTime    = "time"
)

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
		if key == fieldLevel || key == fieldMessage || key == fieldTime {
			continue
		}
		record.AddAttributes(attributeOf(key, value))
	}
	e.logger.Emit(context.Background(), record)
	return len(line), nil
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

package logger

import (
	"context"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New создаёт zap.Logger.
// level: debug | info | warn | error
// format: console — цветной вывод для чтения глазами; json — строка JSON на запись, для Loki.
func New(level, format string) (*zap.Logger, error) {
	var zapLevel zapcore.Level
	if err := zapLevel.UnmarshalText([]byte(level)); err != nil {
		zapLevel = zapcore.InfoLevel
	}

	if format == "json" {
		cfg := zap.NewProductionConfig()
		cfg.Level = zap.NewAtomicLevelAt(zapLevel)
		cfg.EncoderConfig.TimeKey = "ts"
		cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		// Сэмплирование production-конфига отбрасывает повторяющиеся записи под нагрузкой —
		// ровно тогда, когда они нужнее всего.
		cfg.Sampling = nil
		return cfg.Build()
	}

	cfg := zap.NewDevelopmentConfig()
	cfg.Level = zap.NewAtomicLevelAt(zapLevel)
	cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	cfg.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05")
	cfg.EncoderConfig.EncodeCaller = zapcore.ShortCallerEncoder

	return cfg.Build()
}

// Trace — поля trace_id и span_id из контекста: по ним Grafana открывает трейс прямо из
// строки лога. Пусто, если трейса в контексте нет.
func Trace(ctx context.Context) []zap.Field {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return nil
	}
	return []zap.Field{
		zap.String("trace_id", sc.TraceID().String()),
		zap.String("span_id", sc.SpanID().String()),
	}
}

// Ctx — логгер с trace_id и span_id из контекста: строку лога можно связать с запросом и трассой.
// Без трейса в контексте возвращает l как есть.
func Ctx(ctx context.Context, l *zap.Logger) *zap.Logger {
	if f := Trace(ctx); f != nil {
		return l.With(f...)
	}
	return l
}

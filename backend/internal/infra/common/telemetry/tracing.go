// Package telemetry — трассировка OpenTelemetry: включение и перенос контекста трейса
// через границы, которые проходят через БД (строка очереди, payload NOTIFY).
package telemetry

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// InitTracing включает экспорт трейсов, если задан адрес приёмника. Адрес
// (OTEL_EXPORTER_OTLP_ENDPOINT), выборку (OTEL_TRACES_SAMPLER, OTEL_TRACES_SAMPLER_ARG) и
// имя сервиса (OTEL_SERVICE_NAME) SDK читает сам; здесь — только id инстанса, которого в
// стандартных переменных нет. Возвращает функцию остановки: она досылает накопленные спаны.
func InitTracing(ctx context.Context, endpoint, instanceID string) (func(context.Context) error, error) {
	// Формат распространения нужен и без экспорта: от него зависит, что поедет в очередь.
	otel.SetTextMapPropagator(propagation.TraceContext{})
	if endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}
	exp, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create otlp exporter: %w", err)
	}
	res, err := resource.Merge(resource.Default(),
		resource.NewSchemaless(attribute.String("service.instance.id", instanceID)))
	if err != nil {
		return nil, fmt.Errorf("build resource: %w", err)
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp), sdktrace.WithResource(res))
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

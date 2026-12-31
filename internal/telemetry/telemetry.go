package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

const instrumentationName = "github.com/hungtran84/glab-operator"

type Provider struct {
	Enabled        bool
	tracerProvider *sdktrace.TracerProvider
	meterProvider  *sdkmetric.MeterProvider
	loggerProvider *sdklog.LoggerProvider
}

var (
	reconcileCounter metric.Int64Counter
	labReadyHist     metric.Float64Histogram
	labIntCounter    metric.Int64Counter
	otelLogger       *slog.Logger
)

func Init(ctx context.Context, serviceName, serviceVersion string) (*Provider, error) {
	endpoint := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if endpoint == "" {
		return &Provider{Enabled: false}, nil
	}
	if envName := strings.TrimSpace(os.Getenv("OTEL_SERVICE_NAME")); envName != "" {
		serviceName = envName
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
			semconv.ServiceVersion(serviceVersion),
			semconv.ServiceNamespace("glab-platform"),
		),
	)
	if err != nil {
		return nil, err
	}

	hostPort, insecure := parseOTLPEndpoint(endpoint)
	traceOpts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(hostPort)}
	metricOpts := []otlpmetrichttp.Option{otlpmetrichttp.WithEndpoint(hostPort)}
	logOpts := []otlploghttp.Option{otlploghttp.WithEndpoint(hostPort)}
	if insecure {
		traceOpts = append(traceOpts, otlptracehttp.WithInsecure())
		metricOpts = append(metricOpts, otlpmetrichttp.WithInsecure())
		logOpts = append(logOpts, otlploghttp.WithInsecure())
	}

	traceExp, err := otlptracehttp.New(ctx, traceOpts...)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExp), sdktrace.WithResource(res))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	metricExp, err := otlpmetrichttp.New(ctx, metricOpts...)
	if err != nil {
		_ = tp.Shutdown(ctx)
		return nil, err
	}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp, sdkmetric.WithInterval(15*time.Second))),
		sdkmetric.WithResource(res),
	)
	otel.SetMeterProvider(mp)

	logExp, err := otlploghttp.New(ctx, logOpts...)
	if err != nil {
		_ = tp.Shutdown(ctx)
		_ = mp.Shutdown(ctx)
		return nil, err
	}
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(logExp)), sdklog.WithResource(res))
	global.SetLoggerProvider(lp)
	otelLogger = slog.New(otelslog.NewHandler(serviceName, otelslog.WithLoggerProvider(lp)))

	m := mp.Meter(instrumentationName)
	reconcileCounter, _ = m.Int64Counter("kubelab_operator_reconcile_total",
		metric.WithDescription("Total LabSession reconciles by phase and result"))
	labReadyHist, _ = m.Float64Histogram("kubelab_operator_lab_ready_seconds",
		metric.WithDescription("Operator-measured seconds from LabSession creation until Ready"),
		metric.WithUnit("s"))
	labIntCounter, _ = m.Int64Counter("kubelab_operator_lab_interrupted_total",
		metric.WithDescription("Total LabSessions marked Interrupted by operator"))

	return &Provider{
		Enabled:        true,
		tracerProvider: tp,
		meterProvider:  mp,
		loggerProvider: lp,
	}, nil
}

func parseOTLPEndpoint(raw string) (string, bool) {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			return u.Host, u.Scheme == "http"
		}
	}
	return raw, true
}

func (p *Provider) Shutdown(ctx context.Context) error {
	if p == nil || !p.Enabled {
		return nil
	}
	var errs []error
	if p.loggerProvider != nil {
		errs = append(errs, p.loggerProvider.Shutdown(ctx))
	}
	if p.meterProvider != nil {
		errs = append(errs, p.meterProvider.Shutdown(ctx))
	}
	if p.tracerProvider != nil {
		errs = append(errs, p.tracerProvider.Shutdown(ctx))
	}
	return errors.Join(errs...)
}

func Tracer() trace.Tracer {
	return otel.Tracer(instrumentationName)
}

func RecordReconcile(ctx context.Context, phase, result string) {
	if reconcileCounter != nil {
		reconcileCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("phase", phase),
			attribute.String("result", result),
		))
	}
}

func RecordLabReady(ctx context.Context, seconds float64, scenarioID, sessionName string) {
	if labReadyHist != nil && seconds >= 0 {
		labReadyHist.Record(ctx, seconds, metric.WithAttributes(
			attribute.String("scenario_id", scenarioID),
		))
	}
	LogEvent(ctx, "labsession ready", "labsession", sessionName, "scenario_id", scenarioID, "phase", "Ready", "ready_seconds", seconds)
}

func RecordLabInterrupted(ctx context.Context, scenarioID, sessionName, reason string) {
	if labIntCounter != nil {
		labIntCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("scenario_id", scenarioID),
		))
	}
	LogEvent(ctx, "labsession interrupted", "labsession", sessionName, "scenario_id", scenarioID, "phase", "Interrupted", "reason", reason)
}

func LogEvent(ctx context.Context, msg string, args ...any) {
	if otelLogger == nil {
		return
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		args = append(args, "trace_id", sc.TraceID().String(), "span_id", sc.SpanID().String())
	}
	otelLogger.InfoContext(ctx, msg, args...)
}

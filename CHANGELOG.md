# Changelog
## [0.4.0] - 2026-12-31

### Added
- Optional OpenTelemetry instrumentation behind OTEL_EXPORTER_OTLP_ENDPOINT (traces, metrics, and OTLP lifecycle logs; no-op when unset).
- Reconcile spans (LabSession.Reconcile) with labsession, scenario_id, and phase attributes.
- Custom operator metrics: kubelab_operator_reconcile_total, kubelab_operator_lab_ready_seconds, and kubelab_operator_lab_interrupted_total.


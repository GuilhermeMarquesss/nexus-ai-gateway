package chat

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Keep labels bounded. Never use paths, credentials, prompts or model input.
type Metrics struct {
	http.Handler
	requests                    *prometheus.CounterVec
	tokens                      *prometheus.CounterVec
	missing                     prometheus.Counter
	fallback                    prometheus.Counter
	active                      prometheus.Gauge
	duration, first, generation prometheus.Histogram
}

func newMetrics() *Metrics {
	r := prometheus.NewRegistry()
	seconds := []float64{.01, .025, .05, .1, .25, .5, 1, 2, 5, 10, 20, 30, 60, 120, 300, 600}
	m := &Metrics{
		Handler:    promhttp.HandlerFor(r, promhttp.HandlerOpts{}),
		requests:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "nexus_chat_requests_total", Help: "Chat requests by HTTP status and final outcome."}, []string{"status", "outcome"}),
		tokens:     prometheus.NewCounterVec(prometheus.CounterOpts{Name: "nexus_chat_tokens_total", Help: "Provider-reported token costs."}, []string{"direction"}),
		missing:    prometheus.NewCounter(prometheus.CounterOpts{Name: "nexus_chat_unconfirmed_total", Help: "Reserved calls without reliable usage."}),
		fallback:   prometheus.NewCounter(prometheus.CounterOpts{Name: "nexus_chat_fallback_total", Help: "Admitted calls using an authorized fallback."}),
		active:     prometheus.NewGauge(prometheus.GaugeOpts{Name: "nexus_chat_active", Help: "Chat requests in progress."}),
		duration:   prometheus.NewHistogram(prometheus.HistogramOpts{Name: "nexus_chat_duration_seconds", Help: "End-to-end chat handler duration.", Buckets: seconds}),
		first:      prometheus.NewHistogram(prometheus.HistogramOpts{Name: "nexus_chat_first_text_seconds", Help: "Time to first flushed SSE text.", Buckets: seconds}),
		generation: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "nexus_chat_generation_tokens_per_second", Help: "Native Ollama generated tokens per second of evaluation.", Buckets: []float64{1, 2, 5, 10, 15, 20, 30, 40, 50, 75, 100, 150, 250, 500, 1000}}),
	}
	r.MustRegister(m.requests, m.tokens, m.missing, m.fallback, m.active, m.duration, m.first, m.generation)
	for _, direction := range []string{"input", "output"} {
		m.tokens.WithLabelValues(direction)
	}
	return m
}

type observation struct {
	http.ResponseWriter
	m           *Metrics
	start       time.Time
	span        trace.Span
	status      int
	interrupted bool
}

func (m *Metrics) begin(w http.ResponseWriter, r *http.Request) (*observation, context.Context) {
	ctx, span := otel.Tracer("nexus/chat").Start(r.Context(), "chat.completions", trace.WithSpanKind(trace.SpanKindServer))
	span.SetAttributes(attribute.String("nexus.request_id", w.Header().Get("X-Request-ID")))
	m.active.Inc()
	return &observation{ResponseWriter: w, m: m, start: time.Now(), span: span, status: 200}, ctx
}

func (o *observation) Unwrap() http.ResponseWriter { return o.ResponseWriter }
func (o *observation) WriteHeader(status int) {
	o.status = status
	o.ResponseWriter.WriteHeader(status)
}
func (o *observation) firstText() {
	o.m.first.Observe(time.Since(o.start).Seconds())
	o.span.AddEvent("first_text")
}
func (o *observation) account(u *usage) {
	if u == nil {
		o.m.missing.Inc()
		return
	}
	o.m.tokens.WithLabelValues("input").Add(float64(u.Prompt))
	o.m.tokens.WithLabelValues("output").Add(float64(u.Completion))
	o.span.SetAttributes(attribute.Int64("gen_ai.usage.input_tokens", u.Prompt), attribute.Int64("gen_ai.usage.output_tokens", u.Completion))
	if u.evalNanos > 0 && u.Completion > 0 {
		o.m.generation.Observe(float64(u.Completion) / time.Duration(u.evalNanos).Seconds())
	}
}
func (o *observation) end(ctx context.Context) {
	outcome := "ok"
	switch {
	case ctx.Err() == context.Canceled || o.status == 499:
		outcome = "canceled"
	case o.interrupted:
		outcome = "interrupted"
	case o.status >= 500:
		outcome = "error"
	case o.status >= 400:
		outcome = "rejected"
	}
	o.m.active.Dec()
	o.m.duration.Observe(time.Since(o.start).Seconds())
	o.m.requests.WithLabelValues(strconv.Itoa(o.status), outcome).Inc()
	o.span.SetAttributes(attribute.Int("http.response.status_code", o.status), attribute.String("nexus.outcome", outcome))
	if outcome == "error" || outcome == "interrupted" {
		o.span.SetStatus(codes.Error, outcome)
	}
	o.span.End()
}

module example.com/eventsink

go 1.22

require (
	github.com/segmentio/kafka-go v0.4.47
	go.mongodb.org/mongo-driver v1.17.1
	go.opentelemetry.io/otel v1.31.0
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp v1.31.0
	go.opentelemetry.io/otel/sdk v1.31.0
)

require (
	github.com/klauspost/compress v1.17.9 // indirect
	github.com/redis/go-redis/v9 v9.7.0 // indirect
)

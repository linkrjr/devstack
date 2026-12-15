package main

import (
	"context"
	"log"
	"os"

	"github.com/segmentio/kafka-go"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	ctx := context.Background()

	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpoint(getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4318")), otlptracehttp.WithInsecure())
	if err != nil {
		log.Fatal(err)
	}
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter)))

	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(getenv("MONGO_URI", "mongodb://eventsink:eventpw@localhost:27017/events?authSource=admin")))
	if err != nil {
		log.Fatal(err)
	}
	events := mongoClient.Database("events").Collection("raw")

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: []string{getenv("KAFKA_BROKERS", "localhost:9092")},
		Topic:   "events",
		GroupID: "eventsink",
	})
	defer reader.Close()

	for {
		msg, err := reader.ReadMessage(ctx)
		if err != nil {
			log.Fatal(err)
		}
		if _, err := events.InsertOne(ctx, map[string]any{"key": string(msg.Key), "value": string(msg.Value)}); err != nil {
			log.Print(err)
		}
	}
}

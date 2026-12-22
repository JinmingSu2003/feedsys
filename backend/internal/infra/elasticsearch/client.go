package elasticsearch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	es "github.com/elastic/go-elasticsearch/v9"
)

// Open creates a shared client and verifies the connection before returning it.
// The caller owns the client and must call Close on shutdown.
func Open() (*es.TypedClient, error) {
	password := os.Getenv("ELASTIC_PASSWORD")
	if password == "" {
		return nil, errors.New("ELASTIC_PASSWORD is required")
	}

	address := envOrDefault("ELASTICSEARCH_URL", "https://localhost:9200")
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("ELASTICSEARCH_URL must be an HTTPS URL without credentials")
	}

	ca, err := os.ReadFile(envOrDefault("ELASTIC_CA_CERT", ".run/http_ca.crt"))
	if err != nil {
		return nil, fmt.Errorf("read Elasticsearch CA certificate: %w", err)
	}

	client, err := es.NewTyped(
		es.WithAddresses(address),
		es.WithBasicAuth(envOrDefault("ELASTIC_USERNAME", "elastic"), password),
		es.WithCACert(ca),
	)
	if err != nil {
		return nil, fmt.Errorf("create Elasticsearch client: %w", err)
	}

	// NewTyped does not contact the server. Verify TLS and authentication now.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.Info().Do(ctx); err != nil {
		_ = client.Close(ctx)
		return nil, fmt.Errorf("connect to Elasticsearch: %w", err)
	}
	return client, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

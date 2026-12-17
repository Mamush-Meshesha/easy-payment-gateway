package service

import (
	"log"
	"os"
	"strings"

	"github.com/segmentio/kafka-go/sasl/scram"
)

// scramAlgorithm picks the SCRAM hash from KAFKA_SASL_MECHANISM: SCRAM-SHA-512
// (required by Amazon MSK) or SCRAM-SHA-256 (the default). Anything else stops
// the service rather than guessing.
func scramAlgorithm() scram.Algorithm {
	switch m := strings.ToUpper(strings.TrimSpace(os.Getenv("KAFKA_SASL_MECHANISM"))); m {
	case "", "SCRAM-SHA-256":
		return scram.SHA256
	case "SCRAM-SHA-512":
		return scram.SHA512
	default:
		log.Fatalf("KAFKA_SASL_MECHANISM %q is not supported (use SCRAM-SHA-256 or SCRAM-SHA-512)", m)
		return nil
	}
}

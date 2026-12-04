package config

import (
	"fmt"
	"math"
	"os"
	"strconv"
)

type Config struct {
	Addr        string
	RateLimit   float64
	RateBurst   int
	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string
	S3Bucket    string
	S3Secure    bool
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}

	return fallback
}

func Load() (Config, error) {
	c := Config{
		Addr:        env("HTTP_ADDR", ":8080"),
		S3Endpoint:  env("S3_ENDPOINT", "localhost:8333"),
		S3AccessKey: env("S3_ACCESS_KEY", "auditadmin"),
		S3SecretKey: env("S3_SECRET_KEY", "auditsecret123"),
		S3Bucket:    env("S3_BUCKET", "audit-logs"),
	}

	var err error

	c.RateLimit, err = strconv.ParseFloat(
		env("RATE_LIMIT", "1000"),
		64,
	)

	if err != nil ||
		c.RateLimit <= 0 ||
		math.IsNaN(c.RateLimit) ||
		math.IsInf(c.RateLimit, 0) {

		return c, fmt.Errorf(
			"RATE_LIMIT must be a positive finite number",
		)
	}

	c.RateBurst, err = strconv.Atoi(
		env("RATE_BURST", "100"),
	)

	if err != nil || c.RateBurst <= 0 {
		return c, fmt.Errorf(
			"RATE_BURST must be a positive integer",
		)
	}

	c.S3Secure, err = strconv.ParseBool(
		env("S3_SECURE", "false"),
	)

	if err != nil {
		return c, fmt.Errorf(
			"invalid S3_SECURE: %w",
			err,
		)
	}

	return c, nil
}

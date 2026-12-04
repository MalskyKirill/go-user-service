package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-microservice/config"
	"go-microservice/services"
	"go-microservice/storage"
)

func main() {
	cfg, err := config.Load()

	if err != nil {
		log.Fatal(err)
	}

	s3, err := storage.NewS3Storage(
		cfg.S3Endpoint,
		cfg.S3AccessKey,
		cfg.S3SecretKey,
		cfg.S3Bucket,
		cfg.S3Secure,
	)

	if err != nil {
		log.Fatal(err)
	}

	startup, cancel := context.WithTimeout(
		context.Background(),
		90*time.Second,
	)

	err = s3.EnsureBucket(startup)
	cancel()

	if err != nil {
		log.Fatal(err)
	}

	audit := services.NewAuditService(s3)

	service := services.NewUserService(
		storage.NewUserStorage(),
		audit,
	)

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           newHTTPHandler(cfg, service),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	stopped := make(chan os.Signal, 1)

	signal.Notify(
		stopped,
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer signal.Stop(stopped)

	serverErr := make(chan error, 1)

	go func() {
		log.Printf(
			"listening on %s rate=%g burst=%d",
			cfg.Addr,
			cfg.RateLimit,
			cfg.RateBurst,
		)

		serverErr <- server.ListenAndServe()
	}()

	select {
	case <-stopped:
		log.Print("shutdown requested")

	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server failed: %v", err)
		}
	}

	shutdown, done := context.WithTimeout(
		context.Background(),
		20*time.Second,
	)

	defer done()

	if err := server.Shutdown(shutdown); err != nil {
		log.Printf(
			"shutdown failed: %v; pending audit events may be lost",
			err,
		)

		_ = server.Close()
		return
	}

	drained := make(chan struct{})

	go func() {
		audit.Close()
		close(drained)
	}()

	select {
	case <-drained:
		log.Print("audit queue drained")

	case <-shutdown.Done():
		log.Print("audit drain timeout; pending events may be lost")
	}
}

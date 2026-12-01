package data

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"merchant-service/internal/conf"

	"github.com/go-kratos/kratos/v3/log"
	"github.com/google/wire"
	reviewv1 "github.com/muouren17/review-api/api/review/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// ProviderSet supplies the shared clients and repositories to Wire.
var ProviderSet = wire.NewSet(NewReviewServiceClient, NewData, NewBusinessRepo)

// Data holds the clients shared by repositories.
type Data struct {
	reviewClient reviewv1.ReviewClient
}

func NewData(reviewClient reviewv1.ReviewClient, logger *slog.Logger) (*Data, func(), error) {
	cleanup := func() {
		logger.Info("running data cleanup")
	}
	return &Data{reviewClient: reviewClient}, cleanup, nil
}

func NewReviewServiceClient(c *conf.Data) (reviewv1.ReviewClient, func(), error) {
	cfg := c.GetReview()
	target := strings.TrimSpace(cfg.GetTarget())
	if target == "" {
		return nil, nil, errors.New("review gRPC target is required")
	}

	creds := credentials.NewTLS(&tls.Config{})
	if cfg.GetPlaintext() {
		creds = insecure.NewCredentials()
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, nil, fmt.Errorf("create review gRPC client: %w", err)
	}
	cleanup := func() {
		if err := conn.Close(); err != nil {
			log.Error("failed closing the review gRPC connection", "err", err)
		}
	}
	return reviewv1.NewReviewClient(conn), cleanup, nil
}

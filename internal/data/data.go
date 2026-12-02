package data

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"merchant-service/internal/conf"

	consul "github.com/go-kratos/kratos/contrib/registry/consul/v3"
	"github.com/go-kratos/kratos/v3/log"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/google/wire"
	consulapi "github.com/hashicorp/consul/api"
	reviewv1 "github.com/muouren17/evaluation-apis/api/review/v1"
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

func NewReviewServiceClient(c *conf.Data, registry *conf.Registry) (reviewv1.ReviewClient, func(), error) {
	review := c.GetReview()
	target := strings.TrimSpace(review.GetTarget())
	if target == "" {
		return nil, nil, errors.New("review gRPC target is required")
	}

	opts := []kratosgrpc.ClientOption{
		kratosgrpc.WithEndpoint(target),
		kratosgrpc.WithHealthCheck(false),
	}
	if !review.GetPlaintext() {
		opts = append(opts, kratosgrpc.WithTLSConfig(&tls.Config{}))
	}

	if strings.HasPrefix(target, "discovery:") {
		name, ok := strings.CutPrefix(target, "discovery:///")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, nil, errors.New("review discovery target must be discovery:///service-name")
		}

		consulConfig := registry.GetConsul()
		cfg := consulapi.DefaultConfig()
		if address := strings.TrimSpace(consulConfig.GetAddress()); address != "" {
			cfg.Address = address
		}
		if scheme := strings.TrimSpace(consulConfig.GetScheme()); scheme != "" {
			cfg.Scheme = scheme
		}

		client, err := consulapi.NewClient(cfg)
		if err != nil {
			return nil, nil, fmt.Errorf("create Consul client: %w", err)
		}
		opts = append(opts, kratosgrpc.WithDiscovery(consul.New(client)))
	} else {
		opts = append(opts, kratosgrpc.WithTimeout(0))
	}

	conn, err := kratosgrpc.NewClient(context.Background(), opts...)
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

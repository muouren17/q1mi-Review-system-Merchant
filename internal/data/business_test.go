package data

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"merchant-service/internal/biz"
	"merchant-service/internal/conf"

	reviewv1 "github.com/muouren17/evaluation-apis/api/review/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func TestBusinessRepoReplyForwardsToReview(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	server := grpc.NewServer()
	reviewv1.RegisterReviewServer(server, &testReviewServer{})
	t.Cleanup(server.Stop)
	go func() { _ = server.Serve(listener) }()

	consulServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/health/service/review.service" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Consul-Index", "1")
		_, _ = fmt.Fprintf(w, `[{"Service":{"ID":"review-1","Service":"review.service","TaggedAddresses":{"grpc":{"Address":%q}}}}]`,
			"grpc://"+listener.Addr().String())
	}))
	t.Cleanup(consulServer.Close)

	for _, tc := range []struct {
		name     string
		target   string
		registry *conf.Registry
	}{
		{name: "direct", target: listener.Addr().String()},
		{
			name:   "consul",
			target: "discovery:///review.service",
			registry: &conf.Registry{
				Consul: &conf.Registry_Consul{Address: consulServer.Listener.Addr().String(), Scheme: "http"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testBusinessRepoReply(t, tc.target, tc.registry)
		})
	}
}

func testBusinessRepoReply(t *testing.T, target string, registry *conf.Registry) {
	t.Helper()
	client, closeReview, err := NewReviewServiceClient(&conf.Data{
		Review: &conf.Data_Review{Target: target, Plaintext: true},
	}, registry)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeReview)

	sharedData, cleanupData, err := NewData(client, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanupData)

	repo := NewBusinessRepo(sharedData)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	id, err := repo.Reply(ctx, &biz.ReplyParam{
		ReviewID: 12, StoreID: 34, Content: "Thanks", PicInfo: "photo", VideoInfo: "video",
	})
	if err != nil || id != 56 {
		t.Fatalf("Reply returned (%d, %v), want (56, nil)", id, err)
	}
}

type testReviewServer struct {
	reviewv1.UnimplementedReviewServer
}

func (s *testReviewServer) ReplyReview(_ context.Context, req *reviewv1.ReplyReviewRequest) (*reviewv1.ReplyReviewReply, error) {
	want := &reviewv1.ReplyReviewRequest{
		ReviewID: 12, StoreID: 34, Content: "Thanks", PicInfo: "photo", VideoInfo: "video",
	}
	if !proto.Equal(req, want) {
		return nil, status.Errorf(codes.InvalidArgument, "received %v, want %v", req, want)
	}
	return &reviewv1.ReplyReviewReply{ReplyID: 56}, nil
}

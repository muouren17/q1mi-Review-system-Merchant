package data

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"merchant-service/internal/biz"
	"merchant-service/internal/conf"

	reviewv1 "github.com/muouren17/review-api/api/review/v1"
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

	client, closeReview, err := NewReviewServiceClient(&conf.Data{
		Review: &conf.Data_Review{Target: listener.Addr().String(), Plaintext: true},
	})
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

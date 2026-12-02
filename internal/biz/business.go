package biz

import (
	"context"
	"log/slog"
	"time"
)

type Business struct {
	Title     string
	Content   string
	Completed bool
	Status    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TodoRepo is a todo repo.
type BusinessRepo interface {
	Reply(context.Context, *ReplyParam) (int64, error)
	AppealReview(context.Context, *AppealParam) (int64, error)
}

type BusinessUsecase struct {
	repo   BusinessRepo
	logger *slog.Logger
}

func NewBusinessUsecase(repo BusinessRepo, logger *slog.Logger) *BusinessUsecase {
	return &BusinessUsecase{repo: repo, logger: logger}
}

func (uc *BusinessUsecase) CreateReply(ctx context.Context, param *ReplyParam) (int64, error) {
	uc.logger.InfoContext(ctx, "CreateReply")
	return uc.repo.Reply(ctx, param)
}

func (uc *BusinessUsecase) AppealReview(ctx context.Context, param *AppealParam) (int64, error) {
	uc.logger.DebugContext(ctx, "[biz] AppealReview")
	return uc.repo.AppealReview(ctx, param)
}

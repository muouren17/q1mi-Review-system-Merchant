package data

import (
	"context"

	"merchant-service/internal/biz"

	reviewv1 "github.com/muouren17/evaluation-apis/api/review/v1"
)

type BusinessRepo struct {
	data *Data
}

func NewBusinessRepo(data *Data) biz.BusinessRepo {
	return &BusinessRepo{data: data}
}

func (r *BusinessRepo) Reply(ctx context.Context, param *biz.ReplyParam) (int64, error) {
	reply, err := r.data.reviewClient.ReplyReview(ctx, &reviewv1.ReplyReviewRequest{
		ReviewID:  param.ReviewID,
		StoreID:   param.StoreID,
		Content:   param.Content,
		PicInfo:   param.PicInfo,
		VideoInfo: param.VideoInfo,
	})
	if err != nil {
		return 0, err
	}
	return reply.GetReplyID(), nil
}

func (r *BusinessRepo) AppealReview(ctx context.Context, param *biz.AppealParam) (int64, error) {
	reply, err := r.data.reviewClient.AppealReview(ctx, &reviewv1.AppealReviewRequest{
		ReviewID:  param.ReviewID,
		StoreID:   param.StoreID,
		Reason:    param.Reason,
		Content:   param.Content,
		PicInfo:   param.PicInfo,
		VideoInfo: param.VideoInfo,
	})
	if err != nil {
		return 0, err
	}
	return reply.GetAppealID(), nil
}

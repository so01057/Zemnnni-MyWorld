package reviews

import (
	"context"
	"log/slog"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
)

// How hard DeleteReview tries to remove a review's files once its rows are gone.
const (
	removeTries   = 3
	removeTimeout = 30 * time.Second
)

// Removed is what DeleteReview answers: the review that is gone and whether its bucket files went with it.
type Removed struct {
	ReviewID       string  `json:"reviewId"`
	FilesRemovedYn string  `json:"filesRemovedYn"`
	Warning        *string `json:"warning"`
}

/*
Prefix is the bucket folder of a review: its photos, their smaller sizes and the failed run's
usage are all under it. The slash keeps another review whose id starts the same out of it.
*/
func Prefix(reviewID string) string { return "reviews/" + reviewID + "/" }

/*
DeleteReview removes the actor's review in any status, with its photos, drafts and the desktop
app's save results, then its bucket folder (Prefix). Someone else's review is REVIEW009 like
everywhere else (an admin may delete any), and one whose draft is being made REVIEW017. A
database failure leaves everything as it was. Once the rows are committed the answer is a success
whatever the bucket does: when the folder is not cleared after removeTries tries, filesRemovedYn is
N with a warning, and the error log names the review and the prefix left. A post already on Naver
and the Claude call log stay.
*/
func (s *Service) DeleteReview(ctx context.Context, a Actor, id string) (*Removed, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return nil, err
	}
	if err := s.store.DeleteReview(ctx, id); err != nil {
		return nil, err
	}
	s.analyzing.Delete(id)
	out := &Removed{ReviewID: id, FilesRemovedYn: ids.YN(true)}
	if err := s.removeFiles(ctx, id); err != nil {
		slog.ErrorContext(ctx, "[Service] 리뷰 행은 지웠으나 버킷 파일이 남음", "reviewId", id, "prefix", Prefix(id), "result", "FILES_LEFT",
			"err", err)
		warning := "리뷰는 지웠지만 버킷의 " + Prefix(id) + " 아래 파일을 다 지우지 못했습니다. 그 폴더를 버킷에서 직접 지워 주세요."
		out.FilesRemovedYn, out.Warning = ids.YN(false), &warning
		return out, nil
	}
	slog.InfoContext(ctx, "[Service] 리뷰 지움", "reviewId", id, "result", "OK")
	return out, nil
}

/*
removeFiles clears the review's folder, trying again up to removeTries times: a try that stopped
halfway goes on from what is left, and a folder already gone is no error. The rows are gone by
now, so a caller that hung up does not stop it.
*/
func (s *Service) removeFiles(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
	defer cancel()
	var err error
	for try := 1; try <= removeTries; try++ {
		if try > 1 {
			time.Sleep(s.retryWait)
		}
		if err = s.files.DeletePrefix(ctx, Prefix(id)); err == nil {
			return nil
		}
		slog.WarnContext(ctx, "[Service] 리뷰 버킷 파일 지우기 실패", "reviewId", id, "prefix", Prefix(id), "try", try, "err", err)
	}
	return err
}

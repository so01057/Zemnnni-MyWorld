// Package desktop hands out the desktop app (T-40p) to members. The repository is public, so the
// app's zip is not published on GitHub: ops puts it in the review bucket under ObjectKey, an admin
// registers it with its size and SHA-256, the service checks both against the bucket, and members
// read the active release and download its bytes through the service. The service never takes the
// upload itself, so the gateway's request size limit stays as it is.
package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// Bounds of a release.
const (
	MaxBytes int64 = 1 << 30
	MaxNote        = 500
)

// FileName is the zip's name for a version, the name members save it under.
func FileName(version string) string { return "autopost-" + version + "-win64.zip" }

// ObjectKey is where ops puts the zip of a version in the review bucket.
func ObjectKey(version string) string { return Dir(version) + FileName(version) }

// Errors, after the store search's REVIEW032.
var (
	ErrFile = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW033",
		Detail: "버킷의 앱 파일이 없거나 크기·SHA-256이 다릅니다. 파일을 올린 자리와 값을 확인해 주세요."}
	ErrVersionExists = &response.Error{Status: http.StatusConflict, Code: "REVIEW034", Detail: "이미 등록된 버전입니다."}
	ErrNotFound      = &response.Error{Status: http.StatusNotFound, Code: "REVIEW035", Detail: "등록된 데스크톱 앱이 없습니다."}
	ErrActive        = &response.Error{Status: http.StatusConflict, Code: "REVIEW041", Detail: "활성 배포본은 지울 수 없습니다. 먼저 끄거나 다른 배포본을 활성으로 바꿔 주세요."}
	errDuplicate     = errors.New("desktop release version exists")
	errActive        = errors.New("desktop release is active")
)

// Release is one registered build.
type Release struct {
	ReleaseID  string    `json:"releaseId"`
	Version    string    `json:"version"`
	FileName   string    `json:"fileName"`
	ObjectKey  string    `json:"objectKey"`
	ByteSize   int64     `json:"byteSize"`
	SHA256     string    `json:"sha256"`
	Note       *string   `json:"note"`
	ActiveYn   string    `json:"activeYn"`
	CreatedAt  time.Time `json:"createdAt"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

// Latest is what a member sees of the active release.
type Latest struct {
	Version   string    `json:"version"`
	FileName  string    `json:"fileName"`
	ByteSize  int64     `json:"byteSize"`
	SHA256    string    `json:"sha256"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
	URL       string    `json:"url"`
}

// Store is the database side. Repository implements it.
type Store interface {
	List(ctx context.Context) ([]Release, error)
	Active(ctx context.Context) (*Release, error)
	Get(ctx context.Context, id string) (*Release, error)
	VersionExists(ctx context.Context, version string) (bool, error)
	// Register adds r as the active release and turns the others off, in one step.
	Register(ctx context.Context, r Release, actor string) error
	// Activate turns release id on and the others off. It reports false for an unknown id.
	Activate(ctx context.Context, id, actor string) (bool, error)
	// Deactivate turns release id off. It reports false for an unknown id.
	Deactivate(ctx context.Context, id, actor string) (bool, error)
	// Delete removes the row of release id when it is off, committed before it returns. It gives the
	// release it read whenever it read one, also beside an error: nil for an unknown id, errActive
	// for the active one.
	Delete(ctx context.Context, id string) (*Release, error)
}

// Dir is the bucket folder of a version, every file of it under one prefix.
func Dir(version string) string { return "desktop/autopost/" + version + "/" }

// Service holds the rules.
type Service struct {
	store     Store
	files     objectstore.Store
	fileURL   string
	retryWait time.Duration
}

// How hard Delete tries to remove a release's files once its row is gone.
const (
	removeTries   = 3
	removeTimeout = 30 * time.Second
)

// Removed is what Delete answers: the release that is gone and whether its files went with it.
type Removed struct {
	ReleaseID      string  `json:"releaseId"`
	Version        string  `json:"version"`
	FilesRemovedYn string  `json:"filesRemovedYn"`
	Warning        *string `json:"warning"`
}

// NewService builds the service. basePath is the feature path (…/review); the download address
// members get is under it.
func NewService(store Store, files objectstore.Store, basePath string) *Service {
	return &Service{store: store, files: files, fileURL: basePath + "/desktop-releases/latest/file", retryWait: 200 * time.Millisecond}
}

// Input is the registration body.
type Input struct {
	Version  string  `json:"version"`
	FileName string  `json:"fileName"`
	SHA256   string  `json:"sha256"`
	ByteSize int64   `json:"byteSize"`
	Note     *string `json:"note"`
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

/* check validates a registration and gives back the release it describes, not yet checked against the bucket. */
func (in Input) check() (Release, error) {
	fields := map[string]string{}
	in.Version = strings.TrimSpace(in.Version)
	if !reviews.ValidAppVersion(in.Version) {
		fields["version"] = fmt.Sprintf("영문·숫자로 시작하고 영문·숫자·.+_-로 %d자까지 넣어 주세요.", reviews.MaxAppVersion)
	} else if in.FileName != FileName(in.Version) {
		fields["fileName"] = FileName(in.Version) + " 이어야 합니다."
	}
	sum := strings.ToLower(strings.TrimSpace(in.SHA256))
	if !sha256Pattern.MatchString(sum) {
		fields["sha256"] = "SHA-256을 16진수 64자로 넣어 주세요."
	}
	if in.ByteSize < 1 || in.ByteSize > MaxBytes {
		fields["byteSize"] = fmt.Sprintf("1부터 %d 사이의 바이트 수를 넣어 주세요.", MaxBytes)
	}
	note, ok := cleanNote(in.Note)
	if !ok {
		fields["note"] = fmt.Sprintf("%d자까지, 줄바꿈 말고 제어 문자 없이 넣어 주세요.", MaxNote)
	}
	if len(fields) > 0 {
		return Release{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
	}
	return Release{Version: in.Version, FileName: in.FileName, ObjectKey: ObjectKey(in.Version), ByteSize: in.ByteSize,
		SHA256: sum, Note: note}, nil
}

/* cleanNote trims the note, keeps line breaks and tabs, and refuses other control characters and anything longer than MaxNote. Empty is none. */
func cleanNote(note *string) (*string, bool) {
	if note == nil {
		return nil, true
	}
	s := strings.TrimSpace(strings.ReplaceAll(*note, "\r\n", "\n"))
	if s == "" {
		return nil, true
	}
	if utf8.RuneCountInString(s) > MaxNote || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
		return nil, false
	}
	return &s, true
}

/*
Register checks the zip ops put at the version's key against the size and SHA-256 given, reading
it as a stream, and only then adds it as the active release: 400 REVIEW033 when it is missing or
differs, 409 REVIEW034 for a version already registered. The log names the version, the size and
the outcome only.
*/
func (s *Service) Register(ctx context.Context, in Input, actor string) (*Release, error) {
	r, err := in.check()
	if err != nil {
		return nil, err
	}
	exists, err := s.store.VersionExists(ctx, r.Version)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrVersionExists
	}
	if err := s.verify(ctx, r); err != nil {
		return nil, err
	}
	r.ReleaseID, r.ActiveYn = ids.NewULID(), ids.YN(true)
	if err := s.store.Register(ctx, r, actor); err != nil {
		if errors.Is(err, errDuplicate) {
			return nil, ErrVersionExists
		}
		return nil, err
	}
	slog.InfoContext(ctx, "[desktop] 데스크톱 앱 배포본 등록", "version", r.Version, "byteSize", r.ByteSize, "result", "OK")
	return s.store.Get(ctx, r.ReleaseID)
}

/* fileError is REVIEW033 naming what did not match, logged with the version and size only. */
func fileError(ctx context.Context, r Release, field, why string) error {
	slog.WarnContext(ctx, "[desktop] 데스크톱 앱 배포본 등록 거절", "version", r.Version, "byteSize", r.ByteSize, "result", field)
	return &response.Error{Status: ErrFile.Status, Code: ErrFile.Code, Detail: ErrFile.Detail, Fields: map[string]string{field: why}}
}

/* verify streams the object at r's key and compares its size and SHA-256, reading at most one byte more than r says. */
func (s *Service) verify(ctx context.Context, r Release) error {
	rc, size, err := s.files.Open(ctx, r.ObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		return fileError(ctx, r, "objectKey", r.ObjectKey+" 에 파일이 없습니다.")
	}
	if err != nil {
		return err
	}
	defer rc.Close()
	if size >= 0 && size != r.ByteSize {
		return fileError(ctx, r, "byteSize", fmt.Sprintf("버킷의 파일은 %d바이트입니다.", size))
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(rc, r.ByteSize+1))
	if err != nil {
		return err
	}
	if n != r.ByteSize {
		return fileError(ctx, r, "byteSize", "버킷의 파일 크기가 다릅니다.")
	}
	if hex.EncodeToString(h.Sum(nil)) != r.SHA256 {
		return fileError(ctx, r, "sha256", "버킷의 파일 SHA-256이 다릅니다.")
	}
	return nil
}

// List is every release, newest first.
func (s *Service) List(ctx context.Context) ([]Release, error) { return s.store.List(ctx) }

/*
Activate makes release id the one members get, the way back from a bad build. Its file must still
be in the bucket at the registered size (400 REVIEW033); an unknown id is 404 REVIEW035.
Activating the active release changes nothing.
*/
func (s *Service) Activate(ctx context.Context, id, actor string) (*Release, error) {
	r, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, ErrNotFound
	}
	rc, size, err := s.files.Open(ctx, r.ObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, fileError(ctx, *r, "objectKey", r.ObjectKey+" 에 파일이 없습니다.")
	}
	if err != nil {
		return nil, err
	}
	_ = rc.Close()
	if size >= 0 && size != r.ByteSize {
		return nil, fileError(ctx, *r, "byteSize", fmt.Sprintf("버킷의 파일은 %d바이트입니다.", size))
	}
	ok, err := s.store.Activate(ctx, id, actor)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	slog.InfoContext(ctx, "[desktop] 데스크톱 앱 배포본 활성", "version", r.Version, "byteSize", r.ByteSize, "result", "OK")
	return s.store.Get(ctx, id)
}

/*
Deactivate turns release id off, so members get no release until an admin activates or registers
one: latest and its file answer 404 REVIEW035. An unknown id is 404 REVIEW035; turning off a
release already off only records who did it and when.
*/
func (s *Service) Deactivate(ctx context.Context, id, actor string) (*Release, error) {
	ok, err := s.store.Deactivate(ctx, id, actor)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	r, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, ErrNotFound
	}
	slog.InfoContext(ctx, "[desktop] 데스크톱 앱 배포본 비활성", "version", r.Version, "byteSize", r.ByteSize, "result", "OK")
	return r, nil
}

/*
Delete removes an old release: first its row, committed, then every file under its version's
folder (Dir). The active release is 409 REVIEW041 and an unknown id 404 REVIEW035, and a database
failure is an error that leaves the row and the files as they were. Once the row is gone the
answer is a success whatever the bucket does, so a row never points at a folder half removed: the
files no row names are never served. When the bucket fails after removeTries tries, the answer
has filesRemovedYn N and a warning, and the error log names the version, the id and the prefix
left to clean up.
*/
func (s *Service) Delete(ctx context.Context, id string) (*Removed, error) {
	r, err := s.store.Delete(ctx, id)
	if errors.Is(err, errActive) {
		return nil, ErrActive
	}
	if err != nil {
		version := ""
		if r != nil {
			version = r.Version
		}
		slog.ErrorContext(ctx, "[desktop] 데스크톱 앱 배포본 삭제 실패", "version", version, "releaseId", id, "result", "ERROR", "error", err)
		return nil, err
	}
	if r == nil {
		return nil, ErrNotFound
	}
	out := &Removed{ReleaseID: r.ReleaseID, Version: r.Version, FilesRemovedYn: ids.YN(true)}
	if err := s.removeFiles(ctx, *r); err != nil {
		slog.ErrorContext(ctx, "[desktop] 데스크톱 앱 배포본 행은 지웠으나 버킷 파일이 남음", "version", r.Version, "releaseId", r.ReleaseID,
			"prefix", Dir(r.Version), "byteSize", r.ByteSize, "result", "FILES_LEFT", "error", err)
		warning := "배포본은 지웠지만 버킷의 " + Dir(r.Version) + " 아래 파일을 다 지우지 못했습니다. 그 폴더를 버킷에서 직접 지워 주세요."
		out.FilesRemovedYn, out.Warning = ids.YN(false), &warning
		return out, nil
	}
	slog.InfoContext(ctx, "[desktop] 데스크톱 앱 배포본 삭제", "version", r.Version, "releaseId", r.ReleaseID, "byteSize", r.ByteSize, "result", "OK")
	return out, nil
}

/*
removeFiles clears the folder of r's version, trying the same prefix again up to removeTries
times: a try that stopped halfway goes on from what is left, and a folder already gone is no
error. The row is gone by now, so a caller that hung up does not stop it.
*/
func (s *Service) removeFiles(ctx context.Context, r Release) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
	defer cancel()
	var err error
	for try := 1; try <= removeTries; try++ {
		if try > 1 {
			time.Sleep(s.retryWait)
		}
		if err = s.files.DeletePrefix(ctx, Dir(r.Version)); err == nil {
			return nil
		}
		slog.WarnContext(ctx, "[desktop] 데스크톱 앱 배포본 파일 지우기 실패", "version", r.Version, "releaseId", r.ReleaseID,
			"prefix", Dir(r.Version), "try", try, "error", err)
	}
	return err
}

// Latest is the active release, or 404 REVIEW035 when none is.
func (s *Service) Latest(ctx context.Context) (*Latest, error) {
	r, err := s.store.Active(ctx)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, ErrNotFound
	}
	return &Latest{Version: r.Version, FileName: r.FileName, ByteSize: r.ByteSize, SHA256: r.SHA256, Note: r.Note,
		CreatedAt: r.CreatedAt, URL: s.fileURL}, nil
}

/*
OpenLatest gives the active release and a stream of its zip, which the caller closes. No release,
or a release whose file left the bucket, is 404 REVIEW035; a file whose size no longer matches
the registration is a server error, so a member never gets bytes the registration did not check.
*/
func (s *Service) OpenLatest(ctx context.Context) (*Release, io.ReadCloser, error) {
	r, err := s.store.Active(ctx)
	if err != nil {
		return nil, nil, err
	}
	if r == nil {
		return nil, nil, ErrNotFound
	}
	rc, size, err := s.files.Open(ctx, r.ObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		slog.ErrorContext(ctx, "[desktop] 활성 배포본 파일이 버킷에 없음", "version", r.Version, "byteSize", r.ByteSize)
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if size >= 0 && size != r.ByteSize {
		_ = rc.Close()
		slog.ErrorContext(ctx, "[desktop] 활성 배포본 파일 크기가 등록과 다름", "version", r.Version, "byteSize", r.ByteSize, "stored", size)
		return nil, nil, response.ErrInternal
	}
	return r, rc, nil
}

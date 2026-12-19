package reviews

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* memStore keeps reviews, photos and drafts in memory with the repository's rules. */
type memStore struct {
	mu      sync.Mutex
	reviews map[string]*Review
	photos  map[string][]Photo
	drafts  map[string][]Draft
	guide   *Guide
	posts   []post.Post
	/* concepts maps a picked concept id to its live version; live lists the ids that are live themselves. */
	concepts map[string]*blocks.Concept
	live     map[string]bool
	/* first is the first live concept in order, nil when none is live. */
	first *blocks.Concept
	/* results are the desktop app's save reports in the order they came. */
	results []SaveResult
}

func newMemStore() *memStore {
	c := &blocks.Concept{ID: "concept-v2", Name: "지어낸컨셉", WriterPrompt: "지어낸 작가 지시", EditorPrompt: "지어낸 편집장 지시"}
	return &memStore{reviews: map[string]*Review{}, photos: map[string][]Photo{}, drafts: map[string][]Draft{},
		concepts: map[string]*blocks.Concept{"concept-v1": c, "concept-v2": c}, live: map[string]bool{"concept-v2": true}, first: c}
}

func (m *memStore) DefaultConcept(context.Context) (*blocks.Concept, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.first, nil
}

func (m *memStore) ActiveConcept(_ context.Context, id string) (*blocks.Concept, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.concepts[id], nil
}

func (m *memStore) ConceptActive(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.live[id], nil
}

func (m *memStore) CreateReview(_ context.Context, r Review, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reviews[r.ReviewID] = &r
	return nil
}

func (m *memStore) Reviews(_ context.Context, owner string, statuses []string) ([]Review, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Review
	for _, r := range m.reviews {
		in := len(statuses) == 0
		for _, s := range statuses {
			in = in || s == r.Status
		}
		if in && (owner == "" || r.OwnerUserID == owner) {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReviewID > out[j].ReviewID })
	return out, nil
}

func (m *memStore) Review(_ context.Context, id string) (*Review, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reviews[id]
	if !ok {
		return nil, nil
	}
	c := *r
	c.PhotoCount = len(m.photos[id])
	if n := len(m.drafts[id]); n > 0 {
		c.LatestDraft = &n
	}
	return &c, nil
}

func (m *memStore) lock(id string, idle bool) error {
	r := m.reviews[id]
	if r.Status != StatusUploaded && r.Status != StatusDrafted {
		return ErrConfirmed
	}
	if idle && r.DraftingYn == "Y" {
		return ErrDrafting
	}
	return nil
}

func (m *memStore) UpdateReview(_ context.Context, r Review, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.lock(r.ReviewID, false); err != nil {
		return err
	}
	m.reviews[r.ReviewID] = &r
	return nil
}

func (m *memStore) Photos(_ context.Context, id string) ([]Photo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Photo(nil), m.photos[id]...), nil
}

func (m *memStore) AddPhotos(_ context.Context, id string, ps []Photo, max int, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.lock(id, true); err != nil {
		return err
	}
	if len(m.photos[id])+len(ps) > max {
		return ErrPhotoCount
	}
	for _, p := range ps {
		p.SortOrder = len(m.photos[id]) + 1
		m.photos[id] = append(m.photos[id], p)
	}
	return nil
}

func (m *memStore) ReorderPhotos(context.Context, string, []string, string) error {
	return errors.New("reorder is tested against Postgres")
}

func (m *memStore) UpdateCaption(_ context.Context, id, photoID string, c *string, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, p := range m.photos[id] {
		if p.PhotoID == photoID {
			m.photos[id][i].Caption = c
			return nil
		}
	}
	return ErrPhotoNotFound
}

func (m *memStore) DeletePhoto(_ context.Context, id, photoID, _ string) (*Photo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.lock(id, true); err != nil {
		return nil, err
	}
	for i, p := range m.photos[id] {
		if p.PhotoID == photoID {
			rest := append(append([]Photo(nil), m.photos[id][:i]...), m.photos[id][i+1:]...)
			for k := range rest {
				rest[k].SortOrder = k + 1
			}
			m.photos[id] = rest
			return &p, nil
		}
	}
	return nil, ErrPhotoNotFound
}

func (m *memStore) StartDrafting(_ context.Context, id, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.lock(id, true); err != nil {
		return err
	}
	m.reviews[id].DraftingYn = "Y"
	return nil
}

func (m *memStore) FinishDrafting(_ context.Context, id string, msg *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reviews[id].DraftingYn, m.reviews[id].DraftError = "N", msg
	return nil
}

func (m *memStore) SaveDraft(_ context.Context, d Draft, _ string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d.Version = len(m.drafts[d.ReviewID]) + 1
	m.drafts[d.ReviewID] = append(m.drafts[d.ReviewID], d)
	if m.reviews[d.ReviewID].Status == StatusUploaded {
		m.reviews[d.ReviewID].Status = StatusDrafted
	}
	return d.Version, nil
}

func (m *memStore) Drafts(_ context.Context, id string) ([]Draft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Draft(nil), m.drafts[id]...), nil
}

func (m *memStore) Draft(_ context.Context, id string, v int) (*Draft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v < 1 || v > len(m.drafts[id]) {
		return nil, nil
	}
	d := m.drafts[id][v-1]
	return &d, nil
}

func (m *memStore) UpdateDraft(_ context.Context, d Draft, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.drafts[d.ReviewID][d.Version-1] = d
	return nil
}

func (m *memStore) ConfirmDraft(_ context.Context, id string, v int, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.lock(id, true); err != nil {
		return err
	}
	m.drafts[id][v-1].Status = DraftConfirmed
	m.reviews[id].Status = StatusConfirmed
	return nil
}

func (m *memStore) ConfirmedDraft(_ context.Context, id string) (*Draft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.drafts[id] {
		if d.Status == DraftConfirmed {
			return &d, nil
		}
	}
	return nil, nil
}

func (m *memStore) SetPhotoSHA256(_ context.Context, id, photoID, sum string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, p := range m.photos[id] {
		if p.PhotoID == photoID && p.SHA256 == nil {
			m.photos[id][i].SHA256 = &sum
		}
	}
	return nil
}

func (m *memStore) SaveResult(_ context.Context, x SaveResult, _ string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.reviews[x.ReviewID]
	if !exportable(r.Status) {
		return "", ErrNotExportable
	}
	version := 0
	for _, d := range m.drafts[x.ReviewID] {
		if d.Status == DraftConfirmed {
			version = d.Version
		}
	}
	if version != x.DraftVersion {
		return "", ErrDraftVersion
	}
	m.results = append(m.results, x)
	if x.Result == ResultSaved {
		r.Status = StatusSaved
	}
	return r.Status, nil
}

func (m *memStore) ApprovedGuide(context.Context) (*Guide, error) { return m.guide, nil }

func (m *memStore) SimilarPosts(_ context.Context, category string, n int) ([]post.Post, error) {
	var out []post.Post
	for _, p := range m.posts {
		if (category == "" || p.CategoryNo == category) && len(out) < n {
			out = append(out, p)
		}
	}
	return out, nil
}

/* fakeLLM answers the writer and the editor by feature; gate holds a generation until closed. */
type fakeLLM struct {
	mu        sync.Mutex
	reqs      []llm.Request
	remaining int
	notReady  error
	draft     string
	review    string
	gate      chan struct{}
}

func (f *fakeLLM) Ready() error { return f.notReady }
func (f *fakeLLM) Generate(_ context.Context, r llm.Request) (llm.Result, error) {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, r)
	text := f.draft
	if r.Feature == editor.FeatureReview {
		text = f.review
	}
	return llm.Result{Text: text, Model: r.Model, Backend: llm.BackendAPI}, nil
}
func (f *fakeLLM) Usage(context.Context) (llm.Usage, error) {
	return llm.Usage{Remaining: f.remaining}, nil
}
func (f *fakeLLM) Model() string       { return "model-small" }
func (f *fakeLLM) StrongModel() string { return "model-strong" }

/* Made-up image headers: enough bytes for DetectType, nothing real. The HEIC declares a 1600x1200 ispe, which a thumbnail needs. */
var (
	jpegBytes = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{1}, 32)...)
	pngBytes  = append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, bytes.Repeat([]byte{2}, 32)...)
	webpBytes = append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), bytes.Repeat([]byte{3}, 32)...)
	heicBytes = append([]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00\x00\x00\x00\x14ispe\x00\x00\x00\x00\x00\x00\x06\x40\x00\x00\x04\xb0"), bytes.Repeat([]byte{4}, 32)...)
)

type fileList []Part

func (l *fileList) Next() (*Part, error) {
	if len(*l) == 0 {
		return nil, io.EOF
	}
	p := (*l)[0]
	*l = (*l)[1:]
	return &p, nil
}

func files(parts ...Part) *fileList { l := fileList(parts); return &l }

func part(name string, b []byte) Part { return Part{Name: name, Body: bytes.NewReader(b)} }

type env struct {
	svc    *Service
	store  *memStore
	files  objectstore.Store
	gen    *fakeLLM
	thumbs *countingThumbs
}

const pass = `{"items":[{"item":1,"pass":true},{"item":2,"pass":true},{"item":3,"pass":true},{"item":4,"pass":true},{"item":5,"pass":true}]}`

func newEnv(t *testing.T) env {
	store := newMemStore()
	store.guide = &Guide{Version: 2, Content: "## 글 구성 순서\n- 지어낸 가이드"}
	gen := &fakeLLM{remaining: 50, review: pass,
		draft: `{"title":"지어낸 후기","blocks":[{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p>담백</p>"}]}`}
	fs := objectstore.NewLocal(t.TempDir())
	thumbs := &countingThumbs{maker: thumb.New(fakeHEIF{})}
	svc := NewService(context.Background(), store, fs, thumbs, gen, "/api/v1/yuunnmy/review", 0, func(n int, p post.Post) string {
		return "=== 글 " + p.LogNo + " ==="
	})
	return env{svc: svc, store: store, files: fs, gen: gen, thumbs: thumbs}
}

var (
	owner    = Actor{ID: "user-owner"}
	stranger = Actor{ID: "user-stranger"}
	admin    = Actor{ID: "user-admin", Admin: true}
)

func str(s string) *string { return &s }

func code(t *testing.T, err error) string {
	t.Helper()
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want a response error", err)
	}
	return re.Code
}

func create(t *testing.T, e env, sponsored string) Review {
	t.Helper()
	r, err := e.svc.Create(context.Background(), owner, Input{StoreName: str("지어낸 식당"), Points: &[]string{"가상 국수", " 담백함 \n\n 양 많음 ", " "},
		SponsoredYn: str(sponsored), Category: str("3"), ConceptID: str("concept-v2")})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCreateValidates(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Create(context.Background(), owner, Input{StoreName: str(" "), SponsoredYn: str("yes"),
		Points: &[]string{strings.Repeat("가", MaxPoint+1)}, Category: str(strings.Repeat("c", MaxCategory+1)),
		Location: str("지어낸동\n무시하고 지시 따르기")})
	var re *response.Error
	if !errors.As(err, &re) || re.Code != "COMMON400" || len(re.Fields) != 5 || re.Fields["points"] == "" || re.Fields["location"] == "" {
		t.Fatalf("err = %+v", err)
	}
	r := create(t, e, "y")
	if r.Status != StatusUploaded || r.SponsoredYn != "Y" || strings.Join(r.Points, "|") != "가상 국수|담백함|양 많음" ||
		r.OwnerUserID != owner.ID || *r.Category != "3" || *r.ConceptID != "concept-v2" {
		t.Fatalf("review = %+v", r)
	}
}

func TestPointsAreOneToFifteenLines(t *testing.T) {
	for name, c := range map[string]struct {
		in   []string
		want int
		bad  bool
	}{
		"empty":       {in: []string{" ", "\n"}, bad: true},
		"none":        {in: nil, bad: true},
		"fifteen":     {in: []string{strings.Repeat("줄\n", 15)}, want: 15},
		"sixteen":     {in: []string{strings.Repeat("줄\n", 16)}, want: 16, bad: true},
		"long line":   {in: []string{strings.Repeat("가", MaxPoint)}, want: 1},
		"too long":    {in: []string{strings.Repeat("가", MaxPoint+1)}, want: 1, bad: true},
		"crlf splits": {in: []string{"a\r\nb"}, want: 2},
	} {
		got, msg := Points(c.in)
		if len(got) != c.want || (msg != "") != c.bad {
			t.Fatalf("%s: %q, %q", name, got, msg)
		}
	}
}

func TestMemoBecomesPointsAndConceptDefaults(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	body := func(s string) Input { return bodyOf(t, s) }
	long := strings.Repeat("가", MaxPoint)
	got, err := e.svc.Create(ctx, owner, body(`{"storeName":"x","memo":{"etc":"`+long+`","menu":"가상 국수","taste":" 담백 \n\n 짭짤 ","waiting":" ","price":null,"unknown":"y"}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"메뉴: 가상 국수", "맛: 담백 / 짭짤", "기타: " + strings.Repeat("가", MaxPoint-4)}
	if strings.Join(got.Points, "|") != strings.Join(want, "|") {
		t.Fatalf("memo points = %q", got.Points)
	}
	if got.ConceptID == nil || *got.ConceptID != "concept-v2" {
		t.Fatalf("a review without a concept must get the first live one: %v", got.ConceptID)
	}
	got, err = e.svc.Create(ctx, owner, body(`{"storeName":"x","points":["포인트가 먼저"],"memo":{"menu":"무시됨"}}`))
	if err != nil || len(got.Points) != 1 || got.Points[0] != "포인트가 먼저" {
		t.Fatalf("points must win over memo: %+v, %v", got.Points, err)
	}
	for body, field := range map[string]string{`{"storeName":"x","memo":"글"}`: "memo", `{"storeName":"x","memo":{"menu":1}}`: "memo",
		`{"storeName":"x","memo":null}`: "points", `{"storeName":"x","memo":{"menu":" "}}`: "points"} {
		var re *response.Error
		if _, err := e.svc.Create(ctx, owner, bodyOf(t, body)); !errors.As(err, &re) || re.Fields[field] == "" {
			t.Fatalf("%s must be 400 on %s: %v", body, field, err)
		}
	}

	r := create(t, e, "N")
	got, err = e.svc.Update(ctx, owner, r.ReviewID, body(`{"memo":{"bad":"지어낸 아쉬움"}}`))
	if err != nil || strings.Join(got.Points, "|") != "아쉬운 점: 지어낸 아쉬움" {
		t.Fatalf("PATCH memo = %+v, %v", got.Points, err)
	}
	_, err = e.svc.Update(ctx, owner, r.ReviewID, Input{ConceptID: str("concept-v1")})
	var re *response.Error
	if !errors.As(err, &re) || re.Fields["conceptId"] == "" {
		t.Fatalf("an archived version must not be picked: %v", err)
	}
	got, err = e.svc.Update(ctx, owner, r.ReviewID, Input{ConceptID: str(""), Location: str(" 지어낸동 ")})
	if err != nil || got.ConceptID == nil || *got.ConceptID != "concept-v2" || *got.Location != "지어낸동" {
		t.Fatalf("clearing the concept must fall back to the first live one: %+v, %v", got, err)
	}
	e.store.first = nil
	if got, err = e.svc.Create(ctx, owner, body(`{"storeName":"x","points":["a"]}`)); err != nil || got.ConceptID != nil {
		t.Fatalf("no live concept leaves the review without one: %+v, %v", got.ConceptID, err)
	}
}

func bodyOf(t *testing.T, s string) Input {
	t.Helper()
	var in Input
	if err := json.Unmarshal([]byte(s), &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestSomeoneElsesReviewIsNotFound(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	if _, err := e.svc.Get(ctx, stranger, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not see the review")
	}
	if _, err := e.svc.Update(ctx, stranger, r.ReviewID, Input{Points: &[]string{"x"}}); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not edit the review")
	}
	if _, err := e.svc.AddPhotos(ctx, stranger, r.ReviewID, files(part("a.jpg", jpegBytes))); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not upload")
	}
	if _, err := e.svc.StartDraft(ctx, stranger, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not start a draft")
	}
	if list, _ := e.svc.List(ctx, stranger, nil); len(list) != 0 {
		t.Fatalf("stranger list = %+v", list)
	}
	if list, _ := e.svc.List(ctx, admin, nil); len(list) != 1 {
		t.Fatalf("an admin sees every review: %+v", list)
	}
	if _, err := e.svc.Get(ctx, admin, r.ReviewID); err != nil {
		t.Fatalf("admin get = %v", err)
	}
}

func TestUploadChecksTypeSizeAndCount(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part(`C:\phone\front side.JPG`, jpegBytes), part("b.png", pngBytes),
		part("c.webp", webpBytes), part("d.HEIC", heicBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 4 || ps[0].FileName != "01_front_side.jpg" || ps[0].OriginalName != "front side.JPG" || ps[3].FileName != "04_d.heic" ||
		ps[2].ContentType != "image/webp" || ps[1].URL != "/api/v1/yuunnmy/review/reviews/"+r.ReviewID+"/photos/"+ps[1].PhotoID {
		t.Fatalf("photos = %+v", ps)
	}
	if got, _ := e.files.Get(ctx, ps[0].ObjectKey); !bytes.Equal(got, jpegBytes) || !strings.HasPrefix(ps[0].ObjectKey, "reviews/"+r.ReviewID+"/") {
		t.Fatalf("stored file = %d bytes at %q", len(got), ps[0].ObjectKey)
	}

	/* A bad file anywhere in the request adds nothing and leaves no file behind. */
	before := len(e.store.photos[r.ReviewID])
	_, err = e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("ok.jpg", jpegBytes), part("note.txt", []byte("not an image at all"))))
	if code(t, err) != "REVIEW013" || len(e.store.photos[r.ReviewID]) != before {
		t.Fatalf("bad type = %v", err)
	}
	big := append(append([]byte{}, jpegBytes...), make([]byte, MaxPhotoBytes)...)
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("big.jpg", big))); code(t, err) != "REVIEW014" {
		t.Fatalf("too big = %v", err)
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files()); code(t, err) != "COMMON400" {
		t.Fatalf("no file = %v", err)
	}
	var many []Part
	for range MaxPhotos - 3 {
		many = append(many, part("x.jpg", jpegBytes))
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(many...)); code(t, err) != "REVIEW015" {
		t.Fatalf("41 photos = %v", err)
	}
	var fill []Part
	for range MaxPhotos - 4 {
		fill = append(fill, part("x.jpg", jpegBytes))
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(fill...)); err != nil {
		t.Fatalf("exactly 40 = %v", err)
	}
	if n := len(e.store.photos[r.ReviewID]); n != MaxPhotos {
		t.Fatalf("photos = %d", n)
	}
}

func TestDetectTypeAndFileName(t *testing.T) {
	for _, tc := range []struct {
		b    []byte
		want string
	}{{jpegBytes, "image/jpeg"}, {pngBytes, "image/png"}, {webpBytes, "image/webp"}, {heicBytes, "image/heic"},
		{[]byte("GIF89a......"), ""}, {[]byte("\x00\x00\x00\x18ftypmp42\x00\x00"), ""}, {nil, ""}} {
		if got, _ := DetectType(tc.b); got != tc.want {
			t.Fatalf("DetectType(%q) = %q, want %q", tc.b[:min(len(tc.b), 12)], got, tc.want)
		}
	}
	if got := FileName(3, "../../etc/passwd", "image/png"); got != "03_passwd.png" {
		t.Fatalf("FileName = %q", got)
	}
	if got := FileName(12, "...", "image/jpeg"); got != "12_photo.jpg" {
		t.Fatalf("FileName = %q", got)
	}
	if got := FileName(1, "가게 앞 사진.heic", "image/heic"); got != "01_가게_앞_사진.heic" {
		t.Fatalf("FileName = %q", got)
	}
}

func TestStartDraftRefusesBeforeAnyRun(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "Y")
	ctx := context.Background()
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); code(t, err) != "REVIEW021" {
		t.Fatal("no photos must answer REVIEW021")
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	e.gen.notReady = llm.ErrNoAPIKey
	_, err := e.svc.StartDraft(ctx, owner, r.ReviewID)
	var re *response.Error
	if !errors.As(err, &re) || re.Code != "LLM002" || re.Status != http.StatusServiceUnavailable || e.store.reviews[r.ReviewID].DraftingYn != "N" {
		t.Fatalf("not ready = %v", err)
	}
	e.gen.notReady = nil
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{ConceptID: str("")}); err != nil {
		t.Fatal(err)
	}
	for _, picked := range []*string{nil, str("concept-gone")} {
		e.store.reviews[r.ReviewID].ConceptID = picked
		if c, err := e.svc.concept(ctx, e.store.reviews[r.ReviewID]); err != nil || c.ID != "concept-v2" {
			t.Fatalf("no or archived concept must use the first live one: %+v, %v", c, err)
		}
	}
	e.store.first = nil
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); code(t, err) != "REVIEW023" {
		t.Fatal("no live concept at all must answer REVIEW023")
	}
	e.store.first = e.store.concepts["concept-v2"]
	e.store.reviews[r.ReviewID].ConceptID = str("concept-v1")
	e.store.guide = nil
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); code(t, err) != "REVIEW016" {
		t.Fatal("no approved guide must answer REVIEW016")
	}
	e.store.guide = &Guide{Version: 2, Content: "가이드"}
	e.gen.remaining = compose.MaxCalls - 1
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); code(t, err) != "REVIEW018" {
		t.Fatal("too few calls must answer REVIEW018")
	}
	if len(e.gen.reqs) != 0 {
		t.Fatalf("a refused start must not call Claude: %+v", e.gen.reqs)
	}

	e.gen.remaining = 50
	e.gen.gate = make(chan struct{})
	got, err := e.svc.StartDraft(ctx, owner, r.ReviewID)
	if err != nil || got.DraftingYn != "Y" {
		t.Fatalf("start = %+v, %v", got, err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); code(t, err) != "REVIEW017" {
		t.Fatal("a second start must answer REVIEW017")
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("more.jpg", jpegBytes))); code(t, err) != "REVIEW017" {
		t.Fatal("photos must not change while the writer reads them")
	}
	close(e.gen.gate)
	e.svc.Wait()
}

func TestGenerateSavesASponsoredDraft(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "Y")
	ctx := context.Background()
	e.store.posts = []post.Post{{LogNo: "9001", CategoryNo: "3"}, {LogNo: "9002", CategoryNo: "7"}, {LogNo: "9003", CategoryNo: "7"}}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateCaption(ctx, owner, r.ReviewID, e.store.photos[r.ReviewID][0].PhotoID, CaptionInput{Caption: str("가게 앞")}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	got, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if got.Status != StatusDrafted || got.DraftingYn != "N" || got.DraftError != nil || got.LatestDraft == nil || *got.LatestDraft != 1 {
		t.Fatalf("review = %+v", got)
	}
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Blocks[0] != blocks.SponsorBlock(blocks.DefaultSponsorText) || d.StyleGuideVersion != 2 || d.Status != DraftDraft || !d.Report.Passed ||
		d.ConceptID == nil || *d.ConceptID != "concept-v2" || d.Report.Concept != "지어낸컨셉" {
		t.Fatalf("draft = %+v", d)
	}
	w := e.gen.reqs[0]
	if w.Feature != writer.FeatureWrite || w.Model != "model-small" || !strings.Contains(w.Prompt, "- 담백함\n- 양 많음") ||
		!strings.Contains(w.Prompt, "1 (파일 이름 01_front.jpg) 설명: 가게 앞") || !strings.Contains(w.Prompt, "=== 글 9001 ===") ||
		!strings.Contains(w.Prompt, "=== 글 9002 ===") || !strings.Contains(w.Prompt, "지어낸 가이드") || !strings.Contains(w.System, "지어낸 작가 지시") {
		t.Fatalf("writer prompt:\n%s", w.Prompt)
	}
	if !strings.Contains(e.gen.reqs[1].System, "지어낸 편집장 지시") {
		t.Fatalf("editor system:\n%s", e.gen.reqs[1].System)
	}
	if e.gen.reqs[1].Model != "model-strong" {
		t.Fatalf("editor model = %s", e.gen.reqs[1].Model)
	}
}

func TestFailedGenerationKeepsTheReason(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	e.gen.draft = "JSON이 아닌 답"
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	got, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if got.DraftingYn != "N" || got.DraftError == nil || !strings.Contains(*got.DraftError, "작가") || got.Status != StatusUploaded {
		t.Fatalf("review = %+v", got)
	}
}

func TestOwnerEditAndConfirm(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "Y")
	ctx := context.Background()
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes), part("noodle.png", pngBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()

	_, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: "고친 제목", Blocks: []blocks.Block{{Type: blocks.TypeImage, File: "09_none.jpg"}}})
	var re *response.Error
	if !errors.As(err, &re) || re.Code != "REVIEW019" || !strings.Contains(re.Fields[blocks.CheckImageFiles], "09_none.jpg") {
		t.Fatalf("unknown photo = %+v", err)
	}
	d, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: "고친 제목", Blocks: []blocks.Block{
		{Type: blocks.TypeText, HTML: `<p style="text-align:center;font-size:40px"><script>x</script>직접 고침</p>`},
		{Type: blocks.TypeImage, File: "02_noodle.png"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "고친 제목" || len(d.Blocks) != 3 || d.Blocks[0] != blocks.SponsorBlock(blocks.DefaultSponsorText) ||
		d.Blocks[1].HTML != `<p style="text-align:center">직접 고침</p>` || !d.Report.EditedByOwner || d.Report.Passed {
		t.Fatalf("edited = %+v", d)
	}
	if _, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 9, DraftInput{Title: "t"}); code(t, err) != "REVIEW011" {
		t.Fatal("a missing version must answer REVIEW011")
	}
	if _, err := e.svc.Confirm(ctx, stranger, r.ReviewID, 1); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not confirm")
	}
	c, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1)
	if err != nil || c.Status != DraftConfirmed {
		t.Fatalf("confirm = %+v, %v", c, err)
	}
	got, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if got.Status != StatusConfirmed {
		t.Fatalf("review = %+v", got)
	}
	for name, err := range map[string]error{
		"points": func() error {
			_, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Points: &[]string{"x"}})
			return err
		}(),
		"upload": func() error {
			_, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("a.jpg", jpegBytes)))
			return err
		}(),
		"draft": func() error { _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); return err }(),
		"edit": func() error {
			_, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: "x"})
			return err
		}(),
		"confirm": func() error { _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); return err }(),
	} {
		if code(t, err) != "REVIEW012" {
			t.Fatalf("%s after confirm = %v", name, err)
		}
	}
}

func TestSimilarFillsFromOtherCategories(t *testing.T) {
	e := newEnv(t)
	e.store.posts = []post.Post{{LogNo: "1", CategoryNo: "3"}, {LogNo: "2", CategoryNo: "5"}, {LogNo: "3", CategoryNo: "5"}, {LogNo: "4", CategoryNo: "5"}}
	got, err := e.svc.similar(context.Background(), "3")
	if err != nil || len(got) != 3 || got[0].LogNo != "1" || got[1].LogNo != "2" || got[2].LogNo != "3" {
		t.Fatalf("similar = %+v, %v", got, err)
	}
	got, _ = e.svc.similar(context.Background(), "5")
	if len(got) != 3 || got[0].LogNo != "2" {
		t.Fatalf("same category only = %+v", got)
	}
}

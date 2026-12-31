package reviews

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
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
	/* deleted holds the deleted versions, keyed by deletedKey; their drafts keep only ownerFeedback. */
	deleted map[string]bool
	/* templates are the live sponsor templates by id; templateNames their names, live or not. */
	templates     map[string]string
	templateNames map[string]string
	/* keys maps an owner and a request key (keyOf) to the review made with it. */
	keys map[string]string
	/* claims are each review's publish claims; the rest of its publication is in the review. */
	claims map[string][]publishClaim
	/* dueAt is when each daily write came. */
	dueAt []time.Time
}

func deletedKey(id string, v int) string { return fmt.Sprintf("%s/%d", id, v) }

/* visible is the review's drafts that are not deleted, oldest first. */
func (m *memStore) visible(id string) []Draft {
	var out []Draft
	for _, d := range m.drafts[id] {
		if !m.deleted[deletedKey(id, d.Version)] {
			out = append(out, d)
		}
	}
	return out
}

func newMemStore() *memStore {
	c := &blocks.Concept{ID: "concept-v2", Name: "지어낸컨셉", WriterPrompt: "지어낸 작가 지시", EditorPrompt: "지어낸 편집장 지시"}
	return &memStore{reviews: map[string]*Review{}, photos: map[string][]Photo{}, drafts: map[string][]Draft{},
		concepts: map[string]*blocks.Concept{"concept-v1": c, "concept-v2": c}, live: map[string]bool{"concept-v2": true}, first: c,
		deleted: map[string]bool{}, templates: map[string]string{}, templateNames: map[string]string{}, keys: map[string]string{},
		claims: map[string][]publishClaim{}}
}

func (m *memStore) SponsorTemplateHTML(_ context.Context, id string) (*string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.templates[id]
	if !ok {
		return nil, nil
	}
	return &h, nil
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

func keyOf(owner, key string) string { return owner + "/" + key }

/* byKey is the live review the owner made with key, or empty. The caller holds mu. */
func (m *memStore) byKey(owner, key string) string {
	if id := m.keys[keyOf(owner, key)]; m.reviews[id] != nil {
		return id
	}
	return ""
}

func (m *memStore) CreateReview(_ context.Context, r Review, key *string, _ string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if key != nil {
		if id := m.byKey(r.OwnerUserID, *key); id != "" {
			return id, nil
		}
		m.keys[keyOf(r.OwnerUserID, *key)] = r.ReviewID
	}
	m.reviews[r.ReviewID] = &r
	return r.ReviewID, nil
}

func (m *memStore) ReviewIDByKey(_ context.Context, owner, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.byKey(owner, key), nil
}

func (m *memStore) Reviews(_ context.Context, owner string, statuses []string) ([]Review, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Review
	for id := range m.reviews {
		r := m.settled(id)
		in := len(statuses) == 0
		for _, s := range statuses {
			in = in || s == r.Status
		}
		if in && (owner == "" || r.OwnerUserID == owner) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReviewID > out[j].ReviewID })
	return out, nil
}

func (m *memStore) Review(_ context.Context, id string) (*Review, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reviews[id] == nil {
		return nil, nil
	}
	c := m.settled(id)
	c.PhotoCount = len(m.photos[id])
	c.SponsorTemplateName, c.LatestDraft, c.LatestDraftAt = nil, nil, nil
	if c.SponsorTemplateID != nil {
		n := m.templateNames[*c.SponsorTemplateID]
		c.SponsorTemplateName = &n
	}
	if v := m.visible(id); len(v) > 0 {
		n := v[len(v)-1].Version
		c.LatestDraft = &n
		at := v[len(v)-1].CreatedAt
		c.LatestDraftAt = &at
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
	if was := m.reviews[r.ReviewID]; was.PostType != r.PostType {
		if was.DraftingYn == "Y" {
			return ErrPostTypeDrafting
		}
		if len(m.visible(r.ReviewID)) > 0 {
			return ErrPostTypeDrafted
		}
		for i := range m.photos[r.ReviewID] {
			m.photos[r.ReviewID][i].Analysis, m.photos[r.ReviewID][i].AnalysisAt = nil, nil
		}
	}
	m.reviews[r.ReviewID] = &r
	for i, p := range m.photos[r.ReviewID] {
		if p.Menu != nil && *p.Menu != blocks.NoMenu && !hasMenu(r.Menus, *p.Menu) {
			m.photos[r.ReviewID][i].Menu = nil
		}
		if a := p.Analysis; a != nil && a.Menu != nil && !hasMenu(r.Menus, *a.Menu) {
			x := *a
			x.Menu = nil
			m.photos[r.ReviewID][i].Analysis = &x
		}
	}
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

func (m *memStore) UpdatePhoto(_ context.Context, id, photoID string, e PhotoEdit, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.lock(id, false); err != nil {
		return err
	}
	if e.SetMenu && e.Menu != nil && *e.Menu != blocks.NoMenu && !hasMenu(m.reviews[id].Menus, *e.Menu) {
		return errMenuTag()
	}
	for i, p := range m.photos[id] {
		if p.PhotoID == photoID {
			if e.SetCaption {
				m.photos[id][i].Caption = e.Caption
			}
			if e.SetMenu {
				m.photos[id][i].Menu = e.Menu
			}
			if e.SetKind {
				m.photos[id][i].Kind = e.Kind
			}
			if e.SetUse {
				m.photos[id][i].Use = e.Use
			}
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
			/* The repository clears the cover and the photo kept beside it. */
			for k, d := range m.drafts[id] {
				if d.CoverPhotoID != nil && *d.CoverPhotoID == photoID {
					m.drafts[id][k].CoverPhotoID, m.drafts[id][k].AutoCoverPhotoID = nil, nil
				}
			}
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
	if m.reviews[id] == nil {
		return nil
	}
	m.reviews[id].DraftingYn, m.reviews[id].DraftError = "N", msg
	return nil
}

func (m *memStore) SaveDraft(_ context.Context, d Draft, _ string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reviews[d.ReviewID] == nil {
		return 0, ErrReviewNotFound
	}
	d.Version = len(m.drafts[d.ReviewID]) + 1
	d.CreatedAt = time.Now()
	if d.Report != nil && d.Report.Usage != nil {
		t := d.Report.Usage.Total
		d.UsageTotal = &t
	}
	if d.Report != nil {
		d.OwnerFeedback = feedbackSummary(d.Report.OwnerFeedback)
	}
	m.drafts[d.ReviewID] = append(m.drafts[d.ReviewID], d)
	if m.reviews[d.ReviewID].Status == StatusUploaded {
		m.reviews[d.ReviewID].Status = StatusDrafted
	}
	return d.Version, nil
}

func (m *memStore) Drafts(_ context.Context, id string) ([]Draft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.visible(id), nil
}

func (m *memStore) Draft(_ context.Context, id string, v int) (*Draft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v < 1 || v > len(m.drafts[id]) || m.deleted[deletedKey(id, v)] {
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

func (m *memStore) SaveAnalysis(_ context.Context, id, photoID string, a vision.Analysis) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, p := range m.photos[id] {
		if p.PhotoID == photoID {
			at := time.Now()
			m.photos[id][i].Analysis, m.photos[id][i].AnalysisAt = &a, &at
		}
	}
	return nil
}

func (m *memStore) ClearAnalysis(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.photos[id] {
		m.photos[id][i].Analysis, m.photos[id][i].AnalysisAt = nil, nil
	}
	return nil
}

func (m *memStore) SaveResult(_ context.Context, x SaveResult, _ string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := now()
	p, err := m.publication(x.ReviewID).report(x.ClaimID, x.Result, x.ScheduledAt, at)
	if err != nil {
		return "", err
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
	m.keep(x.ReviewID, p)
	return p.at(at).status, nil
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
	/* analysis and menus answer the photo analysis calls; empty answers no photo. fail fails them. */
	analysis string
	menus    string
	fail     error
	gate     chan struct{}
}

/* first is the first request of the feature, or a zero request. */
func (f *fakeLLM) first(feature string) llm.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.reqs {
		if r.Feature == feature {
			return r
		}
	}
	return llm.Request{}
}

/* count is how many requests of the feature came. */
func (f *fakeLLM) count(feature string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.reqs {
		if r.Feature == feature {
			n++
		}
	}
	return n
}

func (f *fakeLLM) Ready() error { return f.notReady }
func (f *fakeLLM) Generate(ctx context.Context, r llm.Request) (llm.Result, error) {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, r)
	text := f.draft
	switch r.Feature {
	case editor.FeatureReview:
		text = f.review
	case vision.FeatureAnalyze, vision.FeatureMenuboard:
		if f.fail != nil {
			return llm.Result{}, f.fail
		}
		text = `{"photos":[]}`
		if r.Feature == vision.FeatureAnalyze && f.analysis != "" {
			text = f.analysis
		}
		if r.Feature == vision.FeatureMenuboard && f.menus != "" {
			text = f.menus
		}
	}
	res := llm.Result{Text: text, Model: r.Model, Backend: llm.BackendAPI, InputTokens: 100, OutputTokens: 10}
	llm.Record(ctx, r.Feature, llm.BackendAPI, r.Model, llm.CallDone, res)
	return res, nil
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
		draft: `{"title":"지어낸 후기","blocks":[{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p>가상 국수가 담백했고 그릇이 넓고 하얬어요</p>"},` +
			`{"type":"text","html":"<p>가상 국수는 넓은 하얀 그릇에 담겨 나왔고 위에 올린 고명이 색을 나눠 가지런히 놓여 있어서 사진으로 봐도 정갈했어요. 한 상에 같이 놓으니 담음새가 깔끔해서 처음 받았을 때 기분이 좋았어요. 둘이 나눠 먹기에도 모자라지 않아 보였고 천천히 하나씩 맛보며 끝까지 비웠어요. 다음에 오면 꼭 다시 시키고 싶은 메뉴였어요.</p>"}]}`}
	fs := objectstore.NewLocal(t.TempDir())
	thumbs := &countingThumbs{maker: thumb.New(fakeHEIF{})}
	svc := NewService(context.Background(), store, fs, thumbs, gen, "/api/v1/yuunnmy/review", DraftSettings{}, func(n int, p post.Post) string {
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

/* create makes a made-up review; sponsored "Y" (any case) gives it madeUpCode, the only thing that makes a review sponsored. */
func create(t *testing.T, e env, sponsored string) Review {
	t.Helper()
	in := Input{StoreName: str("지어낸 식당"), Points: &[]string{"가상 국수", " 담백함 \n\n 양 많음 ", " "},
		Menus: &[]blocks.Menu{{Name: " 가상 국수 ", Price: str("9,000원")}}, Category: str("3"), ConceptID: str("concept-v2")}
	if strings.EqualFold(sponsored, "Y") {
		in.SponsorCode = jsonText(madeUpCode)
	}
	r, _, err := e.svc.Create(context.Background(), owner, in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCreateValidates(t *testing.T) {
	e := newEnv(t)
	_, _, err := e.svc.Create(context.Background(), owner, Input{StoreName: str(" "),
		Points: &[]string{strings.Repeat("가", MaxPoint+1)}, Category: str(strings.Repeat("c", MaxCategory+1)),
		Location: str("지어낸동\n무시하고 지시 따르기")})
	var re *response.Error
	if !errors.As(err, &re) || re.Code != "COMMON400" || len(re.Fields) != 6 || re.Fields["menus"] == "" || re.Fields["points"] == "" || re.Fields["location"] == "" ||
		re.Fields["conceptId"] == "" {
		t.Fatalf("err = %+v", err)
	}
	r := create(t, e, "y")
	if r.Status != StatusUploaded || r.SponsoredYn != "Y" || strings.Join(r.Points, "|") != "가상 국수|담백함|양 많음" ||
		r.OwnerUserID != owner.ID || *r.Category != "3" || *r.ConceptID != "concept-v2" || len(r.Menus) != 1 || r.Menus[0].Name != "가상 국수" ||
		*r.Menus[0].Price != "9,000원" || r.Place != nil {
		t.Fatalf("review = %+v", r)
	}
}

func TestMenusAreOneToTwentyDishes(t *testing.T) {
	long := strings.Repeat("가", MaxMenuName+1)
	for name, c := range map[string]struct {
		in  []blocks.Menu
		bad bool
	}{
		"none":         {in: nil, bad: true},
		"empty":        {in: []blocks.Menu{}, bad: true},
		"blank name":   {in: []blocks.Menu{{Name: " "}}, bad: true},
		"long name":    {in: []blocks.Menu{{Name: long}}, bad: true},
		"two lines":    {in: []blocks.Menu{{Name: "가\n나"}}, bad: true},
		"long price":   {in: []blocks.Menu{{Name: "가", Price: str(strings.Repeat("1", MaxMenuPrice+1))}}, bad: true},
		"no price":     {in: []blocks.Menu{{Name: "가"}, {Name: "나", Price: str(" ")}}},
		"twenty":       {in: make20("가")},
		"twenty-one":   {in: append(make20("가"), blocks.Menu{Name: "나"}), bad: true},
		"longest name": {in: []blocks.Menu{{Name: strings.Repeat("가", MaxMenuName), Price: str(strings.Repeat("1", MaxMenuPrice))}}},
	} {
		got, msg := Menus(c.in)
		if (msg != "") != c.bad {
			t.Fatalf("%s: %+v, %q", name, got, msg)
		}
		if name == "no price" && got[1].Price != nil {
			t.Fatal("a blank price is none")
		}
	}
}

func make20(name string) []blocks.Menu {
	out := make([]blocks.Menu, 20)
	for i := range out {
		out[i] = blocks.Menu{Name: name}
	}
	return out
}

/*
TestMenusAndPlaceOnPatch: menus are required on POST and replaced whole on PATCH, never emptied;
a place is checked, set by an object, cleared by null and kept when the key is missing.
*/
func TestMenusAndPlaceOnPatch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for _, body := range []string{`{"storeName":"x","points":["a"],"conceptId":"concept-v2"}`,
		`{"storeName":"x","points":["a"],"conceptId":"concept-v2","menus":[]}`,
		`{"storeName":"x","points":["a"],"conceptId":"concept-v2","menus":null}`} {
		var re *response.Error
		if _, _, err := e.svc.Create(ctx, owner, bodyOf(t, body)); !errors.As(err, &re) || re.Code != "COMMON400" || re.Fields["menus"] == "" {
			t.Fatalf("%s must be 400 on menus: %v", body, err)
		}
	}
	r := create(t, e, "N")
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, `{"menus":[]}`)); code(t, err) != "COMMON400" {
		t.Fatal("menus must not be emptied")
	}
	got, err := e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, `{"menus":[{"name":"지어낸 만두"},{"name":"지어낸 국수","price":"8,000원"}],`+
		`"place":{"name":"지어낸 식당","roadAddress":"지어낸시 지어낸로 2","mapx":"1270000000","mapy":"375000000","link":""}}`))
	if err != nil || len(got.Menus) != 2 || got.Menus[0].Price != nil || got.Place == nil || got.Place.Name != "지어낸 식당" {
		t.Fatalf("patch = %+v, %v", got, err)
	}
	for _, bad := range []string{`{"place":{"name":""}}`, `{"place":{"name":"x","link":"javascript:alert(1)"}}`,
		`{"place":{"name":"x","mapx":"동쪽"}}`, `{"place":"지어낸 식당"}`, `{"place":{"name":"a\nb"}}`} {
		var re *response.Error
		if _, err := e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, bad)); !errors.As(err, &re) || re.Fields["place"] == "" {
			t.Fatalf("%s must be 400 on place: %v", bad, err)
		}
	}
	got, err = e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, `{"location":"지어낸동"}`))
	if err != nil || got.Place == nil || len(got.Menus) != 2 {
		t.Fatalf("a PATCH without menus or place keeps them: %+v, %v", got, err)
	}
	got, err = e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, `{"place":null}`))
	if err != nil || got.Place != nil {
		t.Fatalf("null clears the place: %+v, %v", got, err)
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

/*
TestMemoIsRefusedAndConceptRequired: a memo key in the body, whatever its value, is 400 REVIEW024
and nothing is stored; POST needs a concept, and PATCH changes it only to a live one, never to none.
*/
func TestMemoIsRefusedAndConceptRequired(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "N")
	before := len(e.store.reviews)
	for _, memo := range []string{`{"menu":"가상 국수"}`, `null`, `"글"`, `{}`} {
		var re *response.Error
		_, _, err := e.svc.Create(ctx, owner, bodyOf(t, `{"storeName":"x","points":["a"],"conceptId":"concept-v2","memo":`+memo+`}`))
		if !errors.As(err, &re) || re.Code != "REVIEW024" || re.Status != http.StatusBadRequest || re.Fields["memo"] == "" {
			t.Fatalf("POST memo %s = %v", memo, err)
		}
		if _, err := e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, `{"points":["바뀜"],"memo":`+memo+`}`)); code(t, err) != "REVIEW024" {
			t.Fatalf("PATCH memo %s = %v", memo, err)
		}
	}
	if len(e.store.reviews) != before || strings.Join(e.store.reviews[r.ReviewID].Points, "|") != "가상 국수|담백함|양 많음" {
		t.Fatal("a refused body must not change anything")
	}

	for _, body := range []string{`{"storeName":"x","points":["a"]}`, `{"storeName":"x","points":["a"],"conceptId":" "}`,
		`{"storeName":"x","points":["a"],"conceptId":null}`} {
		var re *response.Error
		if _, _, err := e.svc.Create(ctx, owner, bodyOf(t, body)); !errors.As(err, &re) || re.Code != "COMMON400" || re.Fields["conceptId"] == "" {
			t.Fatalf("%s must be 400 on conceptId: %v", body, err)
		}
	}
	_, err := e.svc.Update(ctx, owner, r.ReviewID, Input{ConceptID: str("concept-v1")})
	var re *response.Error
	if !errors.As(err, &re) || re.Fields["conceptId"] == "" {
		t.Fatalf("an archived version must not be picked: %v", err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{ConceptID: str("")}); code(t, err) != "COMMON400" {
		t.Fatal("the concept must not be cleared")
	}
	got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Location: str(" 지어낸동 ")})
	if err != nil || got.ConceptID == nil || *got.ConceptID != "concept-v2" || *got.Location != "지어낸동" {
		t.Fatalf("a PATCH without a concept keeps it: %+v, %v", got, err)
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
	jpegs := func(n int) Parts {
		var ps []Part
		for range n {
			ps = append(ps, part("x.jpg", jpegBytes))
		}
		return files(ps...)
	}
	before = len(e.store.photos[r.ReviewID])
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, jpegs(MaxUploadPhotos+1)); code(t, err) != "REVIEW043" || len(e.store.photos[r.ReviewID]) != before {
		t.Fatalf("21 photos in one request = %v", err)
	}
	for n := len(e.store.photos[r.ReviewID]); n < MaxPhotos-1; n = len(e.store.photos[r.ReviewID]) {
		if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, jpegs(min(MaxUploadPhotos, MaxPhotos-1-n))); err != nil {
			t.Fatalf("filling at %d = %v", n, err)
		}
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, jpegs(2)); code(t, err) != "REVIEW015" {
		t.Fatalf("one past the review's most = %v", err)
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, jpegs(1)); err != nil {
		t.Fatalf("exactly the most = %v", err)
	}
	if n := len(e.store.photos[r.ReviewID]); n != MaxPhotos {
		t.Fatalf("photos = %d", n)
	}
}

/* A body cut by the handler's limit answers 413 with the way to split; any other broken body stays 400. */
func TestAnUploadPastTheBodyLimitIs413(t *testing.T) {
	if got := uploadError(fmt.Errorf("multipart: %w", &http.MaxBytesError{Limit: maxUpload})); got != ErrUploadTooLarge ||
		ErrUploadTooLarge.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("past the limit = %v", got)
	}
	if got := uploadError(io.ErrUnexpectedEOF); got != response.ErrInvalidRequest {
		t.Fatalf("a broken body = %v", got)
	}
	if maxUpload != MaxUploadPhotos*MaxPhotoBytes+1<<20 || maxUpload >= MaxPhotos*MaxPhotoBytes {
		t.Fatalf("maxUpload = %d", maxUpload)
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

func TestUploadedNameDropsTheOwnersOrderSoFileNameHasOne(t *testing.T) {
	for _, tc := range []struct{ sent, ct, want string }{
		{"01_외관.jpg", "image/jpeg", "01_외관.jpg"},
		{"3-음식.jpg", "image/jpeg", "01_음식.jpg"},
		{"007 메뉴.png", "image/png", "01_메뉴.png"},
		{"2. 메뉴판.webp", "image/webp", "01_메뉴판.webp"},
		{"가게 앞.jpg", "image/jpeg", "01_가게_앞.jpg"},
		{"01.jpg", "image/jpeg", "01_01.jpg"},
		{"07_.jpg", "image/jpeg", "01_07.jpg"},
		{"20241201_120000.jpg", "image/jpeg", "01_20241201_120000.jpg"},
		{"1인분.jpg", "image/jpeg", "01_1인분.jpg"},
		{"IMG_0001.HEIC", "image/heic", "01_IMG_0001.heic"},
		{"05_IMG_0001.HEIC", "image/heic", "01_IMG_0001.heic"},
		{"3.5배.jpg", "image/jpeg", "01_3_5배.jpg"},
		{"12 - 국수.jpg", "image/jpeg", "01_국수.jpg"},
		{"2024.12.01.jpg", "image/jpeg", "01_2024_12_01.jpg"},
		{"3.jpg", "image/jpeg", "01_3.jpg"},
		{"02_\x00외관\x1f.jpg", "image/jpeg", "01_외관.jpg"},
	} {
		if got := FileName(1, originalName(tc.sent), tc.ct); got != tc.want {
			t.Errorf("FileName(1, originalName(%q)) = %q, want %q", tc.sent, got, tc.want)
		}
	}
	if got := FileName(1, "01_외관.jpg", "image/jpeg"); got != "01_01_외관.jpg" {
		t.Fatalf("a stored name keeps its export name: %q", got)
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
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{ConceptID: str("")}); code(t, err) != "COMMON400" {
		t.Fatal("the concept must not be cleared")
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
	if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, e.store.photos[r.ReviewID][0].PhotoID, PhotoInput{Caption: json.RawMessage(`"가게 앞"`)}); err != nil {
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
	if d.Blocks[0].Type != blocks.TypeSponsorBanner || d.Blocks[0].Code != madeUpClean || d.Blocks[1].Type == blocks.TypeSponsorBanner || d.StyleGuideVersion != 2 || d.Status != DraftDraft || !d.Report.Passed ||
		d.ConceptID == nil || *d.ConceptID != "concept-v2" || d.Report.Concept != "지어낸컨셉" {
		t.Fatalf("draft = %+v", d)
	}
	if u := d.Report.Usage; u == nil || len(u.Calls) != len(e.gen.reqs) || u.Total.APICalls != len(e.gen.reqs) ||
		u.Total.InputTokens != 100*len(e.gen.reqs) || u.Total.UnpricedCalls != len(e.gen.reqs) || u.Calls[0].Warning == "" ||
		u.Calls[0].Step != writer.FeatureWrite || u.PriceTableVersion != llm.PriceTableVersion {
		t.Fatalf("usage = %+v", d.Report.Usage)
	}
	if list, _ := e.svc.Drafts(ctx, owner, r.ReviewID); len(list) != 1 || list[0].UsageTotal == nil ||
		list[0].UsageTotal.APICalls != len(e.gen.reqs) {
		t.Fatalf("the list carries the usage total: %+v", list)
	}
	w := e.gen.reqs[0]
	if w.Feature != writer.FeatureWrite || w.Model != "model-small" || !strings.Contains(w.Prompt, "- 담백함\n- 양 많음") ||
		!strings.Contains(w.Prompt, "1 (파일 이름 01_front.jpg) 설명: 가게 앞") || !strings.Contains(w.Prompt, "=== 글 9001 ===") ||
		!strings.Contains(w.Prompt, "=== 글 9002 ===") || !strings.Contains(w.Prompt, "지어낸 가이드") || !strings.Contains(w.System, "지어낸 작가 지시") {
		t.Fatalf("writer prompt:\n%s", w.Prompt)
	}
	if !strings.Contains(w.Prompt, "## 시킨 메뉴") || !strings.Contains(w.Prompt, "- 가상 국수 (가격: 9,000원)") {
		t.Fatalf("writer prompt must list the menus:\n%s", w.Prompt)
	}
	if last := d.Blocks[len(d.Blocks)-1]; last.Type == blocks.TypePlace {
		t.Fatalf("a review without a place gets no place block: %+v", d.Blocks)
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
	if got.DraftingYn != "N" || got.DraftError == nil || *got.DraftError != compose.MsgUnreadable || got.Status != StatusUploaded {
		t.Fatalf("review = %+v", got)
	}
}

func TestOwnerEditKeepsBold(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	in := []blocks.Block{
		{Type: blocks.TypeText, HTML: "<p><b>지어낸 하나</b> 그리고 <b>지어낸 둘</b></p>"},
		{Type: blocks.TypeText, HTML: "<p><b>지어낸 셋</b> <b>지어낸 넷</b> <b>지어낸 다섯</b> <b>지어낸 여섯</b></p>"},
		{Type: blocks.TypeImage, File: "01_front.jpg"},
	}
	d, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: "고친 제목", Blocks: in})
	if err != nil {
		t.Fatal(err)
	}
	bold := 0
	for _, b := range d.Blocks {
		bold += strings.Count(b.HTML, "<b>")
	}
	if bold != 6 || d.Blocks[0].HTML != in[0].HTML || d.Blocks[1].HTML != in[1].HTML {
		t.Fatalf("the owner's 6 bold runs are saved as set: bold=%d blocks=%+v", bold, d.Blocks)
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
	if d.Title != "고친 제목" || len(d.Blocks) != 3 || d.Blocks[0].Code != madeUpClean ||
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

package handlers

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flatnasgo-backend/config"

	"github.com/gin-gonic/gin"
)

func setupMusicMetaTest(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	musicDir := t.TempDir()
	dataDir := t.TempDir()
	oldMusicDir, oldDataDir := config.MusicDir, config.DataDir
	oldMB, oldLR, oldCAA := musicBrainzBaseURL, lrclibBaseURL, coverArtBaseURL
	config.MusicDir = musicDir
	config.DataDir = dataDir
	t.Cleanup(func() {
		config.MusicDir = oldMusicDir
		config.DataDir = oldDataDir
		musicBrainzBaseURL, lrclibBaseURL, coverArtBaseURL = oldMB, oldLR, oldCAA
		mbThrottleMu.Lock()
		mbLastCall = mbLastCall.Add(-time.Hour)
		mbThrottleMu.Unlock()
	})

	mux := http.NewServeMux()
	mux.HandleFunc("/ws/2/recording", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.Contains(r.URL.Query().Get("query"), "稻香") {
			_, _ = w.Write([]byte(`{"recordings":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"recordings":[{"id":"mbid-1","title":"稻香","score":100,"length":240000,"artist-credit":[{"name":"周杰伦"}],"releases":[{"id":"rel-1","title":"摩杰座","date":"2003-07-31"}]}]}`))
	})
	mux.HandleFunc("/ws/2/recording/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/mbid-2") {
			_, _ = w.Write([]byte(`{"id":"mbid-2","title":"稻香","length":240000,"artist-credit":[{"name":"周杰伦"}],"releases":[{"id":"rel-noart","title":"无封面精选","date":"2000-01-01"},{"id":"rel-art","title":"有封面精选","date":"2001-01-01"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"mbid-1","title":"稻香","length":240000,"isrcs":["TWUM70300100"],"artist-credit":[{"name":"周杰伦"}],"releases":[{"id":"rel-1","title":"摩杰座","date":"2003-07-31"}]}`))
	})
	mux.HandleFunc("/api/get", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("track_name") != "稻香" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"plainLyrics\":\"line1\\nline2\",\"syncedLyrics\":\"[00:01.00]line1\\n[00:02.00]line2\"}"))
	})
	mux.HandleFunc("/caa/release/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/rel-noart") {
			_, _ = w.Write([]byte(`{"images":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"images":[{"front":true}]}`))
	})
	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("q") != "风中有朵雨做的云" {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		_, _ = w.Write([]byte(`[{"trackName":"风中有朵雨做的云","artistName":"孟庭苇","duration":259,"plainLyrics":"风中有朵雨做的云\n一朵雨做的云","syncedLyrics":"[00:01.00]一朵雨做的云\n[00:02.00]云的心里全都是雨"}]`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	musicBrainzBaseURL = srv.URL + "/ws/2"
	lrclibBaseURL = srv.URL + "/api"
	coverArtBaseURL = srv.URL + "/caa"
	mbThrottleMu.Lock()
	mbLastCall = mbLastCall.Add(-time.Hour)
	mbThrottleMu.Unlock()

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("username", "admin")
		c.Next()
	})
	engine.POST("/api/music/meta/search", SearchMusicMeta)
	engine.POST("/api/music/meta/apply", ApplyMusicMeta)
	engine.POST("/api/music/lyrics/fetch", FetchMusicLyrics)
	engine.GET("/api/music/lyrics", GetMusicLyrics)
	engine.GET("/api/music/meta-list", GetMusicMetaList)
	engine.GET("/api/music/cover", GetMusicCover)
	engine.POST("/api/music/upload", UploadMusic)
	engine.POST("/api/music/meta/batch", StartMusicMetaBatch)
	engine.POST("/api/music/meta/batch/cancel", CancelMusicMetaBatch)
	engine.GET("/api/music/meta/batch/status", GetMusicMetaBatchStatus)
	return engine, srv.URL
}

func postJSON(t *testing.T, engine *gin.Engine, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	return rec
}

func TestParseMusicFilename(t *testing.T) {
	artist, title := parseMusicFilename("周杰伦 - 稻香.mp3")
	if artist != "周杰伦" || title != "稻香" {
		t.Fatalf("got (%q,%q)", artist, title)
	}
	artist, title = parseMusicFilename("manual.wav")
	if artist != "" || title != "manual" {
		t.Fatalf("got (%q,%q)", artist, title)
	}
}

func TestMusicMetaSearchApplyAndLyrics(t *testing.T) {
	engine, upstream := setupMusicMetaTest(t)
	name := "周杰伦 - 稻香.mp3"
	if err := os.WriteFile(filepath.Join(config.MusicDir, name), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}

	rec := postJSON(t, engine, "/api/music/meta/search", map[string]string{"path": name})
	if rec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", rec.Code, rec.Body.String())
	}
	var searchResp struct {
		Success    bool                 `json:"success"`
		Candidates []musicMetaCandidate `json:"candidates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &searchResp); err != nil {
		t.Fatal(err)
	}
	if len(searchResp.Candidates) != 1 || searchResp.Candidates[0].MBID != "mbid-1" || searchResp.Candidates[0].Score != 100 || searchResp.Candidates[0].Album != "摩杰座" {
		t.Fatalf("unexpected candidates: %+v", searchResp.Candidates)
	}

	rec = postJSON(t, engine, "/api/music/meta/apply", map[string]string{"path": name, "mbid": "mbid-1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("apply status=%d body=%s", rec.Code, rec.Body.String())
	}
	var applyResp struct {
		Success bool           `json:"success"`
		Meta    musicMetaEntry `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &applyResp); err != nil {
		t.Fatal(err)
	}
	m := applyResp.Meta
	if m.Title != "稻香" || m.Artist != "周杰伦" || m.Album != "摩杰座" || m.Year != "2003" || m.ISRC != "TWUM70300100" {
		t.Fatalf("unexpected meta: %+v", m)
	}
	wantCover := upstream + "/caa/release/rel-1/front-500"
	if m.CoverURL != wantCover {
		t.Fatalf("cover=%q want %q", m.CoverURL, wantCover)
	}

	// meta-list returns stored entry
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/music/meta-list", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("meta-list status=%d", rec.Code)
	}
	var listResp map[string]musicMetaEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp[name].MBID != "mbid-1" {
		t.Fatalf("meta-list=%+v", listResp)
	}

	// lyrics fetch writes same-name .lrc (synced preferred)
	rec = postJSON(t, engine, "/api/music/lyrics/fetch", map[string]string{"path": name})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"found":true`) {
		t.Fatalf("lyrics fetch status=%d body=%s", rec.Code, rec.Body.String())
	}
	lrcData, err := os.ReadFile(filepath.Join(config.MusicDir, "周杰伦 - 稻香.lrc"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lrcData), "[00:01.00]line1") {
		t.Fatalf("lrc content=%q", string(lrcData))
	}

	// lyrics read endpoint
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/music/lyrics?file="+url.QueryEscape(name), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "line1") {
		t.Fatalf("get lyrics status=%d body=%s", rec.Code, rec.Body.String())
	}

	// unknown track -> found:false, no file written
	unknown := "unknown.mp3"
	if err := os.WriteFile(filepath.Join(config.MusicDir, unknown), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	rec = postJSON(t, engine, "/api/music/lyrics/fetch", map[string]string{"path": unknown})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"found":false`) {
		t.Fatalf("unknown lyrics status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(config.MusicDir, "unknown.lrc")); !os.IsNotExist(err) {
		t.Fatalf("unknown.lrc should not exist, stat err=%v", err)
	}
}

func TestMusicMetaBatchCompletesFiles(t *testing.T) {
	engine, _ := setupMusicMetaTest(t)
	if err := os.WriteFile(filepath.Join(config.MusicDir, "周杰伦 - 稻香.mp3"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config.MusicDir, "unknown.mp3"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	rec := postJSON(t, engine, "/api/music/meta/batch", map[string]string{})
	if rec.Code != http.StatusOK {
		t.Fatalf("batch start status=%d body=%s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(30 * time.Second)
	var st musicBatchState
	for time.Now().Before(deadline) {
		rec = httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/music/meta/batch/status", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("batch status http=%d", rec.Code)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		if !st.Running {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st.Running {
		t.Fatalf("batch did not finish: %+v", st)
	}
	if st.Total != 2 || st.Succeeded != 1 || st.Failed != 1 {
		t.Fatalf("unexpected batch state: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(config.MusicDir, "周杰伦 - 稻香.lrc")); err != nil {
		t.Fatalf("lrc missing: %v", err)
	}
	musicMetaMu.Lock()
	store, _ := loadMusicMetaUnlocked()
	musicMetaMu.Unlock()
	if store["周杰伦 - 稻香.mp3"].Album != "摩杰座" {
		t.Fatalf("stored meta=%+v", store["周杰伦 - 稻香.mp3"])
	}
}

func TestApplyPrefersReleaseWithCover(t *testing.T) {
	engine, _ := setupMusicMetaTest(t)
	if err := os.WriteFile(filepath.Join(config.MusicDir, "周杰伦 - 稻香.mp3"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	rec := postJSON(t, engine, "/api/music/meta/apply", map[string]string{
		"path": "周杰伦 - 稻香.mp3",
		"mbid": "mbid-2",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("apply status=%d body=%s", rec.Code, rec.Body.String())
	}
	musicMetaMu.Lock()
	store, _ := loadMusicMetaUnlocked()
	musicMetaMu.Unlock()
	entry := store["周杰伦 - 稻香.mp3"]
	if entry.Album != "有封面精选" {
		t.Fatalf("expected cover release album, got %+v", entry)
	}
	if !strings.HasSuffix(entry.CoverURL, "/release/rel-art/front-500") {
		t.Fatalf("unexpected coverUrl %q", entry.CoverURL)
	}
}

func TestMusicLyricsSearchFallback(t *testing.T) {
	engine, _ := setupMusicMetaTest(t)
	if err := os.WriteFile(filepath.Join(config.MusicDir, "风中有朵雨做的云.wav"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	rec := postJSON(t, engine, "/api/music/lyrics/fetch", map[string]string{"path": "风中有朵雨做的云.wav"})
	if rec.Code != http.StatusOK {
		t.Fatalf("lyrics fetch status=%d body=%s", rec.Code, rec.Body.String())
	}
	data, err := os.ReadFile(filepath.Join(config.MusicDir, "风中有朵雨做的云.lrc"))
	if err != nil {
		t.Fatalf("lrc missing: %v", err)
	}
	if !strings.Contains(string(data), "一朵雨做的云") {
		t.Fatalf("unexpected lrc content: %s", string(data))
	}
}

// id3TestBytes builds a minimal MP3 whose ID3v2.3 tag carries fixed text
// frames, an optional USLT lyrics frame and an optional APIC cover frame.
func id3TestBytes(coverJPEG []byte, lyrics string) []byte {
	var body bytes.Buffer
	frame := func(id string, payload []byte) {
		var hdr [10]byte
		copy(hdr[0:4], id)
		binary.BigEndian.PutUint32(hdr[4:8], uint32(len(payload)))
		body.Write(hdr[:])
		body.Write(payload)
	}
	textFrame := func(id, text string) {
		frame(id, append([]byte{0x03}, text...))
	}
	textFrame("TIT2", "嵌入标题")
	textFrame("TPE1", "嵌入歌手")
	textFrame("TALB", "嵌入专辑")
	textFrame("TYER", "2003")
	textFrame("TCON", "流行")
	if lyrics != "" {
		payload := []byte{0x03}
		payload = append(payload, "eng"...)
		payload = append(payload, 0x00)
		payload = append(payload, lyrics...)
		frame("USLT", payload)
	}
	if len(coverJPEG) > 0 {
		payload := []byte{0x03}
		payload = append(payload, "image/jpeg"...)
		payload = append(payload, 0x00, 0x03, 0x00)
		payload = append(payload, coverJPEG...)
		frame("APIC", payload)
	}
	data := body.Bytes()
	var out bytes.Buffer
	out.WriteString("ID3")
	out.Write([]byte{0x03, 0x00, 0x00})
	size := uint32(len(data))
	out.Write([]byte{byte((size >> 21) & 0x7F), byte((size >> 14) & 0x7F), byte((size >> 7) & 0x7F), byte(size & 0x7F)})
	out.Write(data)
	out.Write([]byte{0xFF, 0xFB, 0x90, 0x00})
	out.Write(make([]byte, 413))
	return out.Bytes()
}

var id3TestCover = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0xFF, 0xD9}

func TestParseEmbeddedTagsMP3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "embedded.mp3")
	if err := os.WriteFile(path, id3TestBytes(id3TestCover, "[00:01.00]嵌入歌词行"), 0644); err != nil {
		t.Fatal(err)
	}
	emb := parseEmbeddedTags(path)
	if emb.Title != "嵌入标题" || emb.Artist != "嵌入歌手" || emb.Album != "嵌入专辑" || emb.Year != "2003" {
		t.Fatalf("unexpected embedded tags: %+v", emb)
	}
	if !strings.Contains(emb.Genre, "流行") {
		t.Fatalf("genre = %q", emb.Genre)
	}
	if !strings.Contains(emb.Lyrics, "嵌入歌词行") {
		t.Fatalf("lyrics = %q", emb.Lyrics)
	}
	if !emb.HasPicture {
		t.Fatal("expected embedded picture")
	}
	pic, err := readEmbeddedPicture(path)
	if err != nil || pic == nil {
		t.Fatalf("picture: %v %v", pic, err)
	}
	if !bytes.Equal(pic.Data, id3TestCover) {
		t.Fatalf("picture bytes mismatch (%d bytes)", len(pic.Data))
	}
}

func TestMergeEmbeddedFillsMissingOnly(t *testing.T) {
	entry := musicMetaEntry{Title: "已有标题", Album: "已有专辑"}
	emb := embeddedTags{Title: "新标题", Artist: "新歌手", Album: "新专辑", Year: "2010", HasPicture: true}
	got := mergeEmbeddedIntoEntry(entry, emb)
	if got.Title != "已有标题" || got.Album != "已有专辑" {
		t.Fatalf("existing fields overwritten: %+v", got)
	}
	if got.Artist != "新歌手" || got.Year != "2010" || !got.EmbeddedCover {
		t.Fatalf("missing fields not filled: %+v", got)
	}
}

func TestGetMusicCoverServesEmbeddedPicture(t *testing.T) {
	engine, _ := setupMusicMetaTest(t)
	if err := os.WriteFile(filepath.Join(config.MusicDir, "cover-test.mp3"), id3TestBytes(id3TestCover, ""), 0644); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/music/cover?file=cover-test.mp3", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "image/jpeg") {
		t.Fatalf("content-type=%q", ct)
	}
	if !bytes.Equal(rec.Body.Bytes(), id3TestCover) {
		t.Fatal("cover body mismatch")
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/music/cover?file=cover-test.mp3", nil)
	req2.Header.Set("If-None-Match", etag)
	engine.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("etag status=%d", rec2.Code)
	}

	if err := os.WriteFile(filepath.Join(config.MusicDir, "plain.mp3"), []byte{0xFF, 0xFB, 0x90, 0x00}, 0644); err != nil {
		t.Fatal(err)
	}
	rec3 := httptest.NewRecorder()
	engine.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/api/music/cover?file=plain.mp3", nil))
	if rec3.Code != http.StatusNotFound {
		t.Fatalf("no-cover status=%d", rec3.Code)
	}
}

func TestCompleteOneUsesEmbeddedTags(t *testing.T) {
	setupMusicMetaTest(t)
	name := "unknown-name.mp3"
	if err := os.WriteFile(filepath.Join(config.MusicDir, name), id3TestBytes(id3TestCover, "[00:01.00]嵌入歌词行"), 0644); err != nil {
		t.Fatal(err)
	}
	outcome, msg := completeOneMusicFile(name)
	if outcome != "succeeded" {
		t.Fatalf("outcome=%q msg=%q", outcome, msg)
	}
	data, err := os.ReadFile(filepath.Join(config.MusicDir, "unknown-name.lrc"))
	if err != nil {
		t.Fatalf("lrc missing: %v", err)
	}
	if !strings.Contains(string(data), "嵌入歌词行") {
		t.Fatalf("lrc content: %s", data)
	}
	musicMetaMu.Lock()
	store, _ := loadMusicMetaUnlocked()
	musicMetaMu.Unlock()
	entry := store[name]
	if entry.Title != "嵌入标题" || entry.Artist != "嵌入歌手" || !entry.EmbeddedCover {
		t.Fatalf("embedded entry not stored: %+v", entry)
	}
}

func TestUploadMusicCompletesEmbeddedAsync(t *testing.T) {
	engine, _ := setupMusicMetaTest(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("files", "上传统一.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(id3TestBytes(id3TestCover, "[00:01.00]嵌入歌词行")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/music/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status=%d body=%s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		musicMetaMu.Lock()
		store, _ := loadMusicMetaUnlocked()
		musicMetaMu.Unlock()
		if e := store["上传统一.mp3"]; e.EmbeddedCover && e.Title == "嵌入标题" {
			if _, err := os.Stat(filepath.Join(config.MusicDir, "上传统一.lrc")); err == nil {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("upload completion did not run: no embedded entry/lrc within 3s")
}

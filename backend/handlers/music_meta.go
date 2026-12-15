package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"flatnasgo-backend/config"
	"flatnasgo-backend/storage"

	"github.com/dhowden/tag"
	"github.com/gin-gonic/gin"
)

// Upstream bases are vars so tests can point them at httptest servers.
var (
	musicBrainzBaseURL  = "https://musicbrainz.org/ws/2"
	lrclibBaseURL       = "https://lrclib.net/api"
	coverArtBaseURL     = "https://coverartarchive.org"
	musicUpstreamClient = &http.Client{Timeout: 20 * time.Second}
	mbThrottleMu        sync.Mutex
	mbLastCall          time.Time
)

const musicUpstreamUserAgent = "Navo/1.2.30 (https://github.com/galvinsandan/navo)"

type musicMetaEntry struct {
	Title         string `json:"title,omitempty"`
	Artist        string `json:"artist,omitempty"`
	Album         string `json:"album,omitempty"`
	Year          string `json:"year,omitempty"`
	Genre         string `json:"genre,omitempty"`
	ISRC          string `json:"isrc,omitempty"`
	MBID          string `json:"mbid,omitempty"`
	ReleaseMBID   string `json:"releaseMbid,omitempty"`
	CoverURL      string `json:"coverUrl,omitempty"`
	EmbeddedCover bool   `json:"embeddedCover,omitempty"`
	DurationSec   int    `json:"durationSec,omitempty"`
}

type musicMetaStore map[string]musicMetaEntry

var musicMetaMu sync.Mutex

func musicMetaFilePath() string {
	return filepath.Join(config.DataDir, "music_meta.json")
}

func loadMusicMetaUnlocked() (musicMetaStore, error) {
	store := musicMetaStore{}
	data, err := os.ReadFile(musicMetaFilePath())
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return store, err
	}
	if len(data) == 0 {
		return store, nil
	}
	if err := json.Unmarshal(data, &store); err != nil {
		return store, err
	}
	if store == nil {
		store = musicMetaStore{}
	}
	return store, nil
}

func saveMusicMetaUnlocked(store musicMetaStore) error {
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(musicMetaFilePath(), data, 0644)
}

// parseMusicFilename splits "Artist - Title" style basenames (without extension).
func parseMusicFilename(name string) (artist, title string) {
	base := validateBaseName(name)
	for _, sep := range []string{" - ", " – ", " — "} {
		if i := strings.Index(base, sep); i > 0 {
			return strings.TrimSpace(base[:i]), strings.TrimSpace(base[i+len(sep):])
		}
	}
	return "", base
}

// stripMusicMountPrefix removes a "<mountId>:" store-key prefix so display
// names and filename-derived titles never leak the mount UUID. Registered
// music mounts resolve via splitMusicMountKey; unregistered UUID-shaped
// prefixes (e.g. a since-removed mount) are stripped by shape.
func stripMusicMountPrefix(name string) string {
	if _, rel, _, qualified := splitMusicMountKey(name); qualified {
		return rel
	}
	idx := strings.Index(name, ":")
	if idx != 36 || !isUUIDShape(name[:idx]) {
		return name
	}
	return name[idx+1:]
}

func isUUIDShape(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}

func validateBaseName(name string) string {
	name = stripMusicMountPrefix(name)
	base := filepath.Base(strings.ReplaceAll(normalizeAssetKey(name), "/", string(filepath.Separator)))
	return strings.TrimSpace(strings.TrimSuffix(base, filepath.Ext(base)))
}

func lrcSidecarPath(absAudioPath string) string {
	return strings.TrimSuffix(absAudioPath, filepath.Ext(absAudioPath)) + ".lrc"
}

// embeddedTags holds the metadata parsed out of a music file's own tags.
type embeddedTags struct {
	Title      string
	Artist     string
	Album      string
	Year       string
	Genre      string
	Lyrics     string
	HasPicture bool
}

func (e embeddedTags) empty() bool {
	return e.Title == "" && e.Artist == "" && e.Album == "" && e.Year == "" && e.Genre == "" && e.Lyrics == "" && !e.HasPicture
}

// parseEmbeddedTags reads title/artist/album/year/genre/lyrics and cover
// presence from the file's embedded tags. Unsupported formats (e.g. WAV)
// and tagless files yield a zero value.
func parseEmbeddedTags(absPath string) embeddedTags {
	var out embeddedTags
	f, err := os.Open(absPath)
	if err != nil {
		return out
	}
	defer f.Close()
	m, err := tag.ReadFrom(f)
	if err != nil || m == nil {
		return out
	}
	out.Title = strings.TrimSpace(m.Title())
	out.Artist = strings.TrimSpace(m.Artist())
	out.Album = strings.TrimSpace(m.Album())
	if y := m.Year(); y > 0 {
		out.Year = strconv.Itoa(y)
	}
	out.Genre = strings.TrimSpace(m.Genre())
	out.Lyrics = strings.TrimSpace(m.Lyrics())
	if pic := m.Picture(); pic != nil && len(pic.Data) > 0 {
		out.HasPicture = true
	}
	return out
}

// readEmbeddedPicture returns the front embedded picture, or nil when the
// file carries none. The returned data aliases nothing the caller must free.
func readEmbeddedPicture(absPath string) (*tag.Picture, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m, err := tag.ReadFrom(f)
	if err != nil {
		return nil, err
	}
	pic := m.Picture()
	if pic == nil || len(pic.Data) == 0 {
		return nil, nil
	}
	return pic, nil
}

// mergeEmbeddedIntoEntry fills empty fields from the file's own tags and
// records embedded-cover presence. Existing values always win.
func mergeEmbeddedIntoEntry(entry musicMetaEntry, emb embeddedTags) musicMetaEntry {
	if entry.Title == "" {
		entry.Title = emb.Title
	}
	if entry.Artist == "" {
		entry.Artist = emb.Artist
	}
	if entry.Album == "" {
		entry.Album = emb.Album
	}
	if entry.Year == "" {
		entry.Year = emb.Year
	}
	if entry.Genre == "" {
		entry.Genre = emb.Genre
	}
	if emb.HasPicture {
		entry.EmbeddedCover = true
	}
	return entry
}

// resolveMusicFile validates a client-supplied music path and returns its
// store key + absolute path. Bare relative paths resolve on the builtin
// mount (historical config.MusicDir); "<mountId>:<rel>" resolves on that
// local mount. See resolveLocalMusicFile in music_mounts.go.
func resolveMusicFile(raw string) (normalized, absPath string, ok bool) {
	return resolveLocalMusicFile(raw)
}

// canModifyMusicFile mirrors DeleteMusic ownership rules for write actions.
func canModifyMusicFile(username, normalized string) bool {
	if username == "admin" {
		return true
	}
	if username == "" {
		return false
	}
	assetMetaMu.Lock()
	defer assetMetaMu.Unlock()
	store, err := loadAssetMetaStoreUnlocked()
	if err != nil {
		return false
	}
	entry, ok := store.Music[normalized]
	if !ok || entry.Owner == nil {
		return false
	}
	owner := strings.TrimSpace(*entry.Owner)
	return owner != "" && owner == username
}

func musicFileVisible(username, normalized string) bool {
	assetMetaMu.Lock()
	defer assetMetaMu.Unlock()
	store, err := loadAssetMetaStoreUnlocked()
	if err != nil {
		return false
	}
	entry := store.Music[normalized]
	return canAccessOwnedAsset(entry.Owner, username)
}

// waitMusicBrainz enforces MusicBrainz etiquette: at most ~1 request/second.
func waitMusicBrainz() {
	mbThrottleMu.Lock()
	defer mbThrottleMu.Unlock()
	if wait := time.Until(mbLastCall.Add(1050 * time.Millisecond)); wait > 0 {
		time.Sleep(wait)
	}
	mbLastCall = time.Now()
}

func musicUpstreamGet(rawURL string, musicBrainz bool) ([]byte, int, error) {
	attempts := 1
	if musicBrainz {
		attempts = 3
	}
	var lastBody []byte
	var lastStatus int
	var lastErr error
	for i := 0; i < attempts; i++ {
		if musicBrainz {
			waitMusicBrainz()
		}
		req, err := http.NewRequest(http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("User-Agent", musicUpstreamUserAgent)
		req.Header.Set("Accept", "application/json")
		resp, err := musicUpstreamClient.Do(req)
		if err != nil {
			return nil, 0, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		retryAfter := resp.Header.Get("Retry-After")
		resp.Body.Close()
		if readErr != nil {
			return nil, resp.StatusCode, readErr
		}
		lastBody, lastStatus, lastErr = body, resp.StatusCode, nil
		if !musicBrainz || (resp.StatusCode != http.StatusServiceUnavailable && resp.StatusCode != http.StatusTooManyRequests) {
			return lastBody, lastStatus, lastErr
		}
		if i == attempts-1 {
			break
		}
		wait := 2 * time.Second
		if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
			wait = time.Duration(secs) * time.Second
		}
		if wait > 15*time.Second {
			wait = 15 * time.Second
		}
		time.Sleep(wait)
	}
	return lastBody, lastStatus, lastErr
}

type mbArtistCredit struct {
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
}

func joinArtistCredit(credits []mbArtistCredit) string {
	var b strings.Builder
	for i, c := range credits {
		b.WriteString(c.Name)
		if i < len(credits)-1 {
			b.WriteString(c.JoinPhrase)
		}
	}
	return strings.TrimSpace(b.String())
}

type mbRelease struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Date  string `json:"date"`
}

type mbRecordingItem struct {
	ID           string           `json:"id"`
	Title        string           `json:"title"`
	Score        int              `json:"score"`
	Length       int64            `json:"length"`
	Isrcs        []string         `json:"isrcs"`
	ArtistCredit []mbArtistCredit `json:"artist-credit"`
	Releases     []mbRelease      `json:"releases"`
}

type mbSearchResponse struct {
	Recordings []mbRecordingItem `json:"recordings"`
}

type musicMetaCandidate struct {
	MBID        string `json:"mbid"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album,omitempty"`
	Date        string `json:"date,omitempty"`
	ReleaseMBID string `json:"releaseMbid,omitempty"`
	DurationSec int    `json:"durationSec,omitempty"`
	Score       int    `json:"score"`
}

func mbCandidate(rec mbRecordingItem) musicMetaCandidate {
	cand := musicMetaCandidate{
		MBID:   rec.ID,
		Title:  rec.Title,
		Artist: joinArtistCredit(rec.ArtistCredit),
		Score:  rec.Score,
	}
	if rec.Length > 0 {
		cand.DurationSec = int(rec.Length / 1000)
	}
	if len(rec.Releases) > 0 {
		cand.Album = rec.Releases[0].Title
		cand.Date = rec.Releases[0].Date
		cand.ReleaseMBID = rec.Releases[0].ID
	}
	return cand
}

type musicMetaRequest struct {
	Path string `json:"path"`
	MBID string `json:"mbid"`
}

func bindMusicMetaFile(c *gin.Context) (normalized string, resolved storage.Resolved, rel string, ok bool) {
	var req musicMetaRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "path_required"})
		return "", storage.Resolved{}, "", false
	}
	normalized, resolved, rel, ok = resolveMusicMountFile(c.Request.Context(), req.Path)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "file_not_found"})
		return "", storage.Resolved{}, "", false
	}
	username := c.GetString("username")
	if username == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "unauthorized"})
		return "", storage.Resolved{}, "", false
	}
	if !canModifyMusicFile(username, normalized) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "permission_denied"})
		return "", storage.Resolved{}, "", false
	}
	return normalized, resolved, rel, true
}

func mbSearchCandidates(artist, title string) ([]musicMetaCandidate, int, error) {
	esc := func(s string) string { return strings.ReplaceAll(s, `"`, "") }
	query := fmt.Sprintf(`recording:"%s"`, esc(title))
	if artist != "" {
		query = fmt.Sprintf(`recording:"%s" AND artist:"%s"`, esc(title), esc(artist))
	}
	rawURL := strings.TrimRight(musicBrainzBaseURL, "/") + "/recording?query=" +
		url.QueryEscape(query) + "&fmt=json&limit=10"
	body, status, err := musicUpstreamGet(rawURL, true)
	if err != nil {
		return nil, status, err
	}
	if status != http.StatusOK {
		return nil, status, nil
	}
	var searchResp mbSearchResponse
	if err := json.Unmarshal(body, &searchResp); err != nil {
		return nil, status, err
	}
	candidates := make([]musicMetaCandidate, 0, len(searchResp.Recordings))
	for _, rec := range searchResp.Recordings {
		candidates = append(candidates, mbCandidate(rec))
	}
	return candidates, status, nil
}

func caaReleaseHasFront(releaseMBID string) bool {
	rawURL := strings.TrimRight(coverArtBaseURL, "/") + "/release/" + url.PathEscape(releaseMBID)
	body, status, err := musicUpstreamGet(rawURL, false)
	if err != nil || status != http.StatusOK {
		return false
	}
	var idx struct {
		Images []struct {
			Front bool `json:"front"`
		} `json:"images"`
	}
	if err := json.Unmarshal(body, &idx); err != nil {
		return false
	}
	for _, im := range idx.Images {
		if im.Front {
			return true
		}
	}
	return false
}

// pickCoverRelease returns the front-500 cover URL of the first release (up to
// six probed) that actually has front artwork, aligning album/year/mbid with
// that release. Returns "" when no probed release has a front cover.
func pickCoverRelease(releases []mbRelease, entry *musicMetaEntry) string {
	limit := len(releases)
	if limit > 6 {
		limit = 6
	}
	for i := 0; i < limit; i++ {
		rel := releases[i]
		if !caaReleaseHasFront(rel.ID) {
			continue
		}
		if i > 0 {
			entry.Album = rel.Title
			entry.ReleaseMBID = rel.ID
			entry.Year = ""
			if len(rel.Date) >= 4 {
				entry.Year = rel.Date[:4]
			}
		}
		return strings.TrimRight(coverArtBaseURL, "/") + "/release/" + rel.ID + "/front-500"
	}
	return ""
}

func mbFetchRecordingEntry(mbid string) (musicMetaEntry, int, error) {
	rawURL := strings.TrimRight(musicBrainzBaseURL, "/") + "/recording/" +
		url.PathEscape(mbid) + "?inc=artist-credits+releases+isrcs&fmt=json"
	body, status, err := musicUpstreamGet(rawURL, true)
	if err != nil {
		return musicMetaEntry{}, status, err
	}
	if status != http.StatusOK {
		return musicMetaEntry{}, status, nil
	}
	var rec mbRecordingItem
	if err := json.Unmarshal(body, &rec); err != nil {
		return musicMetaEntry{}, status, err
	}
	cand := mbCandidate(rec)
	entry := musicMetaEntry{
		Title:       cand.Title,
		Artist:      cand.Artist,
		Album:       cand.Album,
		MBID:        cand.MBID,
		ReleaseMBID: cand.ReleaseMBID,
		DurationSec: cand.DurationSec,
	}
	if len(cand.Date) >= 4 {
		entry.Year = cand.Date[:4]
	}
	if len(rec.Isrcs) > 0 {
		entry.ISRC = rec.Isrcs[0]
	}
	if len(rec.Releases) > 0 {
		entry.CoverURL = pickCoverRelease(rec.Releases, &entry)
	}
	return entry, status, nil
}

// SearchMusicMeta returns MusicBrainz recording candidates for a local file.
func SearchMusicMeta(c *gin.Context) {
	normalized, _, _, ok := bindMusicMetaFile(c)
	if !ok {
		return
	}
	artist, title := parseMusicFilename(normalized)
	candidates, status, err := mbSearchCandidates(artist, title)
	if err != nil {
		if status == http.StatusOK {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "upstream_bad_response"})
		} else {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "upstream_failed"})
		}
		return
	}
	if status != http.StatusOK {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "upstream_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "candidates": candidates})
}

// ApplyMusicMeta fetches a MusicBrainz recording by MBID and stores the
// completed metadata for the local file.
func ApplyMusicMeta(c *gin.Context) {
	var req musicMetaRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Path) == "" || strings.TrimSpace(req.MBID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "path_and_mbid_required"})
		return
	}
	// Reuse the shared guard via a synthetic bind is awkward (body consumed),
	// so validate inline with the same helpers.
	normalized, _, _, ok := resolveMusicMountFile(c.Request.Context(), req.Path)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "file_not_found"})
		return
	}
	username := c.GetString("username")
	if username == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "unauthorized"})
		return
	}
	if !canModifyMusicFile(username, normalized) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "permission_denied"})
		return
	}
	mbid := strings.TrimSpace(req.MBID)
	entry, status, err := mbFetchRecordingEntry(mbid)
	if err != nil {
		if status == http.StatusOK {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "upstream_bad_response"})
		} else {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "upstream_failed"})
		}
		return
	}
	if status != http.StatusOK {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "upstream_failed"})
		return
	}

	musicMetaMu.Lock()
	store, err := loadMusicMetaUnlocked()
	if err != nil {
		musicMetaMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "meta_load_failed"})
		return
	}
	store[normalized] = entry
	if err := saveMusicMetaUnlocked(store); err != nil {
		musicMetaMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "meta_save_failed"})
		return
	}
	musicMetaMu.Unlock()
	c.JSON(http.StatusOK, gin.H{"success": true, "meta": entry})
}

type lyricsQuery struct {
	artist   string
	title    string
	album    string
	duration int
}

func normalizeLyricsMatch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// lrclibSearchFallback searches LRCLIB by title alone and selects the result
// whose track name matches a candidate title, preferring the closest duration.
// This covers cases where /get fails on traditional/simplified variants.
func lrclibSearchFallback(titles []string, duration int) (string, bool, bool, bool, error) {
	seen := map[string]bool{}
	rateLimited := false
	for _, title := range titles {
		title = strings.TrimSpace(title)
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true
		params := url.Values{}
		params.Set("q", title)
		rawURL := strings.TrimRight(lrclibBaseURL, "/") + "/search?" + params.Encode()
		body, status, err := musicUpstreamGet(rawURL, false)
		if err != nil {
			return "", false, false, rateLimited, err
		}
		if status == http.StatusTooManyRequests {
			rateLimited = true
			continue
		}
		if status != http.StatusOK {
			continue
		}
		var items []struct {
			TrackName    string  `json:"trackName"`
			Duration     float64 `json:"duration"`
			PlainLyrics  string  `json:"plainLyrics"`
			SyncedLyrics string  `json:"syncedLyrics"`
		}
		if err := json.Unmarshal(body, &items); err != nil {
			return "", false, false, rateLimited, err
		}
		want := normalizeLyricsMatch(title)
		bestText := ""
		bestSynced := false
		bestDiff := -1
		for _, it := range items {
			if normalizeLyricsMatch(it.TrackName) != want {
				continue
			}
			text := strings.TrimSpace(it.SyncedLyrics)
			itemSynced := text != ""
			if !itemSynced {
				text = strings.TrimSpace(it.PlainLyrics)
			}
			if text == "" {
				continue
			}
			diff := -1
			if duration > 0 && it.Duration > 0 {
				diff = int(it.Duration) - duration
				if diff < 0 {
					diff = -diff
				}
			}
			if bestText == "" || (diff >= 0 && (bestDiff < 0 || diff < bestDiff)) {
				bestText, bestSynced, bestDiff = text, itemSynced, diff
				if diff == 0 {
					break
				}
			}
		}
		if bestText != "" {
			return bestText, bestSynced, true, false, nil
		}
	}
	return "", false, false, rateLimited, nil
}

func lookupLyricsText(artist, title, album string, duration int, parsedArtist, parsedTitle string) (string, bool, bool, bool, error) {
	queries := []lyricsQuery{{artist: artist, title: title, album: album, duration: duration}}
	if parsedArtist != "" && (parsedArtist != artist || parsedTitle != title) {
		queries = append(queries, lyricsQuery{artist: parsedArtist, title: parsedTitle})
	}
	text := ""
	synced := false
	rateLimited := false
	for _, q := range queries {
		params := url.Values{}
		params.Set("track_name", q.title)
		params.Set("artist_name", q.artist)
		if q.album != "" {
			params.Set("album_name", q.album)
		}
		if q.duration > 0 {
			params.Set("duration", strconv.Itoa(q.duration))
		}
		rawURL := strings.TrimRight(lrclibBaseURL, "/") + "/get?" + params.Encode()
		body, status, err := musicUpstreamGet(rawURL, false)
		if err != nil {
			return "", false, false, rateLimited, err
		}
		if status == http.StatusTooManyRequests {
			rateLimited = true
			continue
		}
		if status == http.StatusNotFound {
			continue
		}
		if status != http.StatusOK {
			return "", false, false, rateLimited, fmt.Errorf("lrclib status %d", status)
		}
		var lrResp struct {
			PlainLyrics  string `json:"plainLyrics"`
			SyncedLyrics string `json:"syncedLyrics"`
		}
		if err := json.Unmarshal(body, &lrResp); err != nil {
			return "", false, false, rateLimited, err
		}
		text = strings.TrimSpace(lrResp.SyncedLyrics)
		synced = text != ""
		if !synced {
			text = strings.TrimSpace(lrResp.PlainLyrics)
		}
		if text != "" {
			break
		}
	}
	if text == "" {
		fbText, fbSynced, fbFound, fbRateLimited, fbErr := lrclibSearchFallback([]string{title, parsedTitle}, duration)
		if fbErr != nil {
			return "", false, false, rateLimited, fbErr
		}
		if fbFound {
			return fbText, fbSynced, true, false, nil
		}
		return "", false, false, rateLimited || fbRateLimited, nil
	}
	return text, synced, true, false, nil
}

// FetchMusicLyrics looks lyrics up on LRCLIB and stores them as a same-name
// .lrc sidecar next to the audio file.
func FetchMusicLyrics(c *gin.Context) {
	normalized, resolved, rel, ok := bindMusicMetaFile(c)
	if !ok {
		return
	}
	parsedArtist, parsedTitle := parseMusicFilename(normalized)
	artist, title := parsedArtist, parsedTitle
	album := ""
	duration := 0
	musicMetaMu.Lock()
	if store, err := loadMusicMetaUnlocked(); err == nil {
		if entry, exists := store[normalized]; exists {
			if entry.Title != "" {
				title = entry.Title
			}
			if entry.Artist != "" {
				artist = entry.Artist
			}
			album = entry.Album
			duration = entry.DurationSec
		}
	}
	musicMetaMu.Unlock()
	if artist == "" {
		artist = "Unknown Artist"
	}
	text, synced, found, rateLimited, err := lookupLyricsText(artist, title, album, duration, parsedArtist, parsedTitle)
	if rateLimited {
		c.JSON(http.StatusTooManyRequests, gin.H{"success": false, "error": "rate_limited"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "upstream_failed"})
		return
	}
	if !found {
		c.JSON(http.StatusOK, gin.H{"success": true, "found": false})
		return
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := writeMusicLyricsSidecar(c.Request.Context(), resolved, rel, text); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "save_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"found":   true,
		"synced":  synced,
		"file":    path.Base(musicLrcRel(rel)),
	})
}

// GetMusicLyrics returns the same-name .lrc sidecar content for a track.
func GetMusicLyrics(c *gin.Context) {
	raw := c.Query("file")
	normalized, resolved, rel, ok := resolveMusicMountFile(c.Request.Context(), raw)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "no_lyrics"})
		return
	}
	username := c.GetString("username")
	if !musicFileVisible(username, normalized) {
		c.JSON(http.StatusOK, gin.H{"success": true, "found": false, "text": ""})
		return
	}
	if data, exists := readMusicLyricsSidecar(c.Request.Context(), resolved, rel); exists {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"text":    string(data),
			"file":    path.Base(musicLrcRel(rel)),
		})
		return
	}
	if localPath, cleanup, mok := materializeMusicFile(c.Request.Context(), resolved, rel); mok {
		defer cleanup()
		if emb := parseEmbeddedTags(localPath); emb.Lyrics != "" {
			c.JSON(http.StatusOK, gin.H{"success": true, "text": emb.Lyrics, "file": path.Base(rel)})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "found": false, "text": ""})
}

// GetMusicCover serves the picture embedded in the music file itself.
func GetMusicCover(c *gin.Context) {
	raw := c.Query("file")
	normalized, resolved, rel, ok := resolveMusicMountFile(c.Request.Context(), raw)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "no_cover"})
		return
	}
	if !musicFileVisible(c.GetString("username"), normalized) {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "no_cover"})
		return
	}
	localPath, cleanup, mok := materializeMusicFile(c.Request.Context(), resolved, rel)
	if !mok {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "no_cover"})
		return
	}
	defer cleanup()
	pic, err := readEmbeddedPicture(localPath)
	if err != nil || pic == nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "no_cover"})
		return
	}
	etag := fmt.Sprintf("\"%d\"", len(pic.Data))
	if resolved.Type == storage.TypeLocal {
		if absPath, aok := localMusicAbsPath(resolved, rel); aok {
			if info, serr := os.Stat(absPath); serr == nil {
				etag = fmt.Sprintf("\"%d-%d\"", info.Size(), info.ModTime().Unix())
			}
		}
	}
	c.Header("Cache-Control", "private, max-age=86400")
	if etag != "" {
		c.Header("ETag", etag)
		if c.GetHeader("If-None-Match") == etag {
			c.Status(http.StatusNotModified)
			return
		}
	}
	contentType := pic.MIMEType
	if contentType == "" {
		contentType = http.DetectContentType(pic.Data)
	}
	c.Data(http.StatusOK, contentType, pic.Data)
}

// GetMusicMetaList returns completed metadata entries visible to the caller.
func GetMusicMetaList(c *gin.Context) {
	username := c.GetString("username")
	assetMetaMu.Lock()
	assets, err := loadAssetMetaStoreUnlocked()
	assetMetaMu.Unlock()
	if err != nil {
		c.JSON(http.StatusOK, musicMetaStore{})
		return
	}
	musicMetaMu.Lock()
	store, err := loadMusicMetaUnlocked()
	musicMetaMu.Unlock()
	if err != nil {
		c.JSON(http.StatusOK, musicMetaStore{})
		return
	}
	out := musicMetaStore{}
	for key, entry := range store {
		asset := assets.Music[key]
		if canAccessOwnedAsset(asset.Owner, username) {
			if entry.CoverURL == "" && entry.EmbeddedCover {
				entry.CoverURL = "/api/music/cover?file=" + url.QueryEscape(key)
			}
			out[key] = entry
		}
	}
	c.JSON(http.StatusOK, out)
}

type musicBatchState struct {
	Success   bool     `json:"success"`
	Running   bool     `json:"running"`
	Cancelled bool     `json:"cancelled"`
	Done      int      `json:"done"`
	Total     int      `json:"total"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Skipped   int      `json:"skipped"`
	Current   string   `json:"current,omitempty"`
	Errors    []string `json:"errors"`
}

var batchMu sync.Mutex
var batchState musicBatchState
var batchCancel bool

func snapshotMusicBatch() musicBatchState {
	batchMu.Lock()
	defer batchMu.Unlock()
	out := batchState
	out.Errors = append([]string(nil), batchState.Errors...)
	if out.Errors == nil {
		out.Errors = []string{}
	}
	return out
}

// StartMusicMetaBatch starts the background one-click completion job.
func StartMusicMetaBatch(c *gin.Context) {
	username := c.GetString("username")
	if username == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "unauthorized"})
		return
	}
	batchMu.Lock()
	if batchState.Running {
		batchMu.Unlock()
		c.JSON(http.StatusOK, gin.H{"success": true, "started": false, "running": true})
		return
	}
	batchState = musicBatchState{Success: true, Running: true, Errors: []string{}}
	batchCancel = false
	batchMu.Unlock()
	go runMusicMetaBatch(username)
	c.JSON(http.StatusOK, gin.H{"success": true, "started": true, "running": true})
}

func CancelMusicMetaBatch(c *gin.Context) {
	batchMu.Lock()
	batchCancel = true
	batchMu.Unlock()
	c.JSON(http.StatusOK, snapshotMusicBatch())
}

func GetMusicMetaBatchStatus(c *gin.Context) {
	c.JSON(http.StatusOK, snapshotMusicBatch())
}

func listMusicFilesForBatch(username string) []string {
	assetMetaMu.Lock()
	store, err := loadAssetMetaStoreUnlocked()
	assetMetaMu.Unlock()
	if err != nil {
		return nil
	}
	files := []string{}
	mounts, err := musicResolvedMounts()
	if err != nil {
		return files
	}
	ctx := context.Background()
	for _, m := range mounts {
		list, lerr := listMountMusicFiles(ctx, m)
		if lerr != nil {
			continue
		}
		for _, rel := range list {
			key := musicMountKey(m, rel)
			if canAccessOwnedAsset(store.Music[key].Owner, username) {
				files = append(files, key)
			}
		}
	}
	return files
}

func completeOneMusicFile(normalized string) (string, string) {
	key, resolved, rel, ok := resolveMusicMountFile(context.Background(), normalized)
	if !ok {
		return "failed", "file_not_found"
	}
	normalized = key
	musicMetaMu.Lock()
	store, _ := loadMusicMetaUnlocked()
	entry, hasMeta := store[normalized]
	musicMetaMu.Unlock()
	hasMeta = hasMeta && entry.Title != ""

	lrcExists := musicLyricsSidecarExists(context.Background(), resolved, rel)

	// Embedded tags in the file itself fill anything the store does not have
	// yet, and embedded lyrics become the sidecar when none exists.
	emb := embeddedTags{}
	if localPath, cleanup, mok := materializeMusicFile(context.Background(), resolved, rel); mok {
		emb = parseEmbeddedTags(localPath)
		cleanup()
	}
	changed := false
	if !emb.empty() {
		merged := mergeEmbeddedIntoEntry(entry, emb)
		if merged != entry {
			entry = merged
			changed = true
		}
		hasMeta = entry.Title != ""
	}
	if !lrcExists && emb.Lyrics != "" {
		text := emb.Lyrics
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if werr := writeMusicLyricsSidecar(context.Background(), resolved, rel, text); werr == nil {
			lrcExists = true
			changed = true
		}
	}
	if changed {
		musicMetaMu.Lock()
		store, _ := loadMusicMetaUnlocked()
		if store == nil {
			store = musicMetaStore{}
		}
		store[normalized] = entry
		_ = saveMusicMetaUnlocked(store)
		musicMetaMu.Unlock()
	}
	if hasMeta && lrcExists {
		if changed {
			return "succeeded", ""
		}
		return "skipped", ""
	}

	parsedArtist, parsedTitle := parseMusicFilename(normalized)
	if !hasMeta {
		candidates, status, serr := mbSearchCandidates(parsedArtist, parsedTitle)
		if serr != nil || status != http.StatusOK {
			return "failed", "search_failed"
		}
		var best *musicMetaCandidate
		for i := range candidates {
			if best == nil || candidates[i].Score > best.Score {
				best = &candidates[i]
			}
		}
		if best == nil || best.Score < 80 {
			return "failed", "未找到可靠候选"
		}
		newEntry, status, serr := mbFetchRecordingEntry(best.MBID)
		if serr != nil || status != http.StatusOK {
			return "failed", "lookup_failed"
		}
		entry = mergeEmbeddedIntoEntry(newEntry, emb)
		musicMetaMu.Lock()
		store, _ := loadMusicMetaUnlocked()
		if store == nil {
			store = musicMetaStore{}
		}
		store[normalized] = entry
		_ = saveMusicMetaUnlocked(store)
		musicMetaMu.Unlock()
	}
	if lrcExists {
		return "succeeded", ""
	}
	artist, title := parsedArtist, parsedTitle
	if entry.Artist != "" {
		artist = entry.Artist
	}
	if entry.Title != "" {
		title = entry.Title
	}
	if artist == "" {
		artist = "Unknown Artist"
	}
	text, _, found, rateLimited, err := lookupLyricsText(artist, title, entry.Album, entry.DurationSec, parsedArtist, parsedTitle)
	if rateLimited {
		return "failed", "歌词请求限流"
	}
	if err != nil {
		return "failed", "lyrics_upstream_failed"
	}
	if !found {
		return "failed", "未找到歌词"
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := writeMusicLyricsSidecar(context.Background(), resolved, rel, text); err != nil {
		return "failed", "save_failed"
	}
	return "succeeded", ""
}

func runMusicMetaBatch(username string) {
	defer func() {
		batchMu.Lock()
		batchState.Running = false
		batchState.Current = ""
		batchMu.Unlock()
	}()
	files := listMusicFilesForBatch(username)
	batchMu.Lock()
	batchState.Total = len(files)
	batchMu.Unlock()
	for _, rel := range files {
		batchMu.Lock()
		if batchCancel {
			batchState.Cancelled = true
			batchMu.Unlock()
			break
		}
		batchState.Current = rel
		batchMu.Unlock()

		outcome, msg := completeOneMusicFile(rel)

		batchMu.Lock()
		batchState.Done++
		switch outcome {
		case "succeeded":
			batchState.Succeeded++
		case "skipped":
			batchState.Skipped++
		default:
			batchState.Failed++
			if msg != "" && len(batchState.Errors) < 50 {
				batchState.Errors = append(batchState.Errors, rel+": "+msg)
			}
		}
		batchMu.Unlock()
		time.Sleep(300 * time.Millisecond)
	}
}

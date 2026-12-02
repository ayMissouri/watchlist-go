package music

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

const lrclibBaseURL = "https://lrclib.net"

type lyricsClient struct {
	httpClient *http.Client
	baseURL    string
	cache      *ttlCache
}

func newLyricsClient() *lyricsClient {
	return &lyricsClient{
		httpClient: &http.Client{Timeout: 6 * time.Second},
		baseURL:    lrclibBaseURL,
		cache:      newTTLCache(),
	}
}

func (c *lyricsClient) get(ctx context.Context, track models.MusicTrack) models.LyricsData {
	if cached, ok := c.cache.get(track.ID); ok {
		if lyrics, ok := cached.(models.LyricsData); ok {
			return lyrics
		}
	}
	lyrics, err := c.fetch(ctx, track)
	if err != nil {
		log.Printf("music lyrics: %v", err)
		lyrics = models.EmptyLyrics(track.ID)
	}
	c.cache.forever(track.ID, lyrics)
	return lyrics
}

func (c *lyricsClient) request(ctx context.Context, path string, query url.Values) (any, bool, error) {
	u := c.baseURL + path
	if encoded := query.Encode(); encoded != "" {
		u += "?" + encoded
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "VyseTV/1.0.0")
	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, false, nil
	}
	var value any
	decoder := json.NewDecoder(res.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, false, err
	}
	return value, true, nil
}

func exactQuery(artist, title string, track models.MusicTrack, exact bool) url.Values {
	query := url.Values{"artist_name": {artist}, "track_name": {title}}
	if exact {
		if track.Album != "" && track.Album != "Single" {
			query.Set("album_name", track.Album)
		}
		if track.DurationSeconds > 0 {
			query.Set("duration", strconv.Itoa(track.DurationSeconds))
		}
	}
	return query
}

func (c *lyricsClient) fetch(ctx context.Context, track models.MusicTrack) (models.LyricsData, error) {
	empty := models.EmptyLyrics(track.ID)
	value, ok, err := c.request(ctx, "/api/get", exactQuery(track.Artist, track.Title, track, true))
	if err != nil {
		return empty, err
	}
	if ok {
		if object, ok := value.(map[string]any); ok {
			if lyrics, found := lyricsFromObject(track.ID, object); found {
				return lyrics, nil
			}
		}
	}

	artist, title := cleanLyricsName(track.Artist), cleanLyricsName(track.Title)
	value, ok, err = c.request(ctx, "/api/get", exactQuery(artist, title, track, false))
	if err != nil {
		return empty, err
	}
	if ok {
		if object, ok := value.(map[string]any); ok {
			if lyrics, found := lyricsFromObject(track.ID, object); found {
				return lyrics, nil
			}
		}
	}

	value, ok, err = c.request(ctx, "/api/search", url.Values{"q": {strings.TrimSpace(artist + " " + title)}})
	if err != nil {
		return empty, err
	}
	if ok {
		if list, ok := value.([]any); ok && len(list) > 0 {
			if object, ok := list[0].(map[string]any); ok {
				if lyrics, found := lyricsFromObject(track.ID, object); found {
					return lyrics, nil
				}
			}
		}
	}
	return empty, nil
}

func lyricsFromObject(trackID string, object map[string]any) (models.LyricsData, bool) {
	synced := strings.TrimSpace(firstString(object, "syncedLyrics"))
	plain := firstString(object, "plainLyrics")
	if synced != "" {
		if plain == "" {
			plain = synced
		}
		return models.LyricsData{
			TrackID:     trackID,
			IsSynced:    true,
			PlainLyrics: plain,
			SyncedLines: parseLRC(synced),
		}, true
	}
	if strings.TrimSpace(plain) != "" {
		return models.LyricsData{TrackID: trackID, PlainLyrics: plain, SyncedLines: []models.LyricsLine{}}, true
	}
	return models.EmptyLyrics(trackID), false
}

var (
	parenthesesPattern  = regexp.MustCompile(`\([^)]*\)`)
	bracketsPattern     = regexp.MustCompile(`\[[^\]]*\]`)
	trailingDashPattern = regexp.MustCompile(`- .*`)
	featPattern         = regexp.MustCompile(`(?i)feat\..*`)
	ftPattern           = regexp.MustCompile(`(?i)ft\..*`)
	lrcLinePattern      = regexp.MustCompile(`^\[(\d{2}):(\d{2})\.?(\d{2,3})?\](.*)$`)
)

func cleanLyricsName(value string) string {
	value = parenthesesPattern.ReplaceAllString(value, "")
	value = bracketsPattern.ReplaceAllString(value, "")
	value = trailingDashPattern.ReplaceAllString(value, "")
	value = featPattern.ReplaceAllString(value, "")
	value = ftPattern.ReplaceAllString(value, "")
	return strings.TrimSpace(value)
}

func parseLRC(value string) []models.LyricsLine {
	lines := []models.LyricsLine{}
	for _, line := range strings.Split(value, "\n") {
		match := lrcLinePattern.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
		if match == nil {
			continue
		}
		minutes, _ := strconv.Atoi(match[1])
		seconds, _ := strconv.Atoi(match[2])
		fraction := 0
		if match[3] != "" {
			fraction, _ = strconv.Atoi(match[3])
			if len(match[3]) == 2 {
				fraction *= 10
			}
		}
		lines = append(lines, models.LyricsLine{
			TimestampMs: minutes*60000 + seconds*1000 + fraction,
			Text:        strings.TrimSpace(match[4]),
		})
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].TimestampMs < lines[j].TimestampMs })
	return lines
}

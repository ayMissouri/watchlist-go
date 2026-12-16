package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"
)

const (
	animeListsURL     = "https://raw.githubusercontent.com/Fribb/anime-lists/master/anime-list-full.json"
	animeListsRefresh = 24 * time.Hour
	animeListsRetry   = 10 * time.Minute
	bannerTimeout     = 3 * time.Second
)

func (c *Client) keepTmdbPaths() {
	for {
		wait := animeListsRefresh
		if err := c.loadTmdbPaths(context.Background(), animeListsURL); err != nil {
			log.Printf("meta: anime lists: %v", err)
			wait = animeListsRetry
		}
		time.Sleep(wait)
	}
}

func (c *Client) loadTmdbPaths(ctx context.Context, u string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upstream returned %d", resp.StatusCode)
	}
	var rows []struct {
		MalID int `json:"mal_id"`
		Tmdb  struct {
			TV    int   `json:"tv"`
			Movie []int `json:"movie"`
		} `json:"themoviedb_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	paths := map[int]string{}
	for _, r := range rows {
		switch {
		case r.MalID == 0:
		case r.Tmdb.TV != 0:
			paths[r.MalID] = "/tv/" + strconv.Itoa(r.Tmdb.TV)
		case len(r.Tmdb.Movie) > 0:
			paths[r.MalID] = "/movie/" + strconv.Itoa(r.Tmdb.Movie[0])
		}
	}
	if len(paths) == 0 {
		return errors.New("no TMDB matches in it")
	}
	c.tmdbPaths.Store(&paths)
	return nil
}

func (c *Client) animeBanner(ctx context.Context, malID int) string {
	ctx, cancel := context.WithTimeout(ctx, bannerTimeout)
	defer cancel()

	if paths := c.tmdbPaths.Load(); paths != nil && (*paths)[malID] != "" {
		path := (*paths)[malID]
		banner, err := cached(c, "banner"+path, detailCacheTTL, func() (string, error) {
			var d struct {
				BackdropPath string `json:"backdrop_path"`
			}
			err := c.get(ctx, path, nil, &d)
			return image(backdropSize, d.BackdropPath), ignoreNotFound(err)
		})
		if err != nil {
			log.Printf("meta: banner for anime %d: %v", malID, err)
		}
		if banner != "" {
			return banner
		}
	}

	banner, err := cached(c, "banner/anilist/"+strconv.Itoa(malID), detailCacheTTL, func() (string, error) {
		banner, err := c.anilistBanner(ctx, malID)
		return banner, ignoreNotFound(err)
	})
	if err != nil {
		log.Printf("meta: AniList banner for anime %d: %v", malID, err)
	}
	return banner
}

func (c *Client) anilistBanner(ctx context.Context, malID int) (string, error) {
	body, err := json.Marshal(map[string]any{
		"query":     `query($id:Int){Media(idMal:$id,type:ANIME){bannerImage}}`,
		"variables": map[string]int{"id": malID},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.anilistURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	var res struct {
		Data struct {
			Media struct {
				BannerImage string `json:"bannerImage"`
			} `json:"Media"`
		} `json:"data"`
	}
	err = c.do(req, "anilist", &res)
	return res.Data.Media.BannerImage, err
}

func ignoreNotFound(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

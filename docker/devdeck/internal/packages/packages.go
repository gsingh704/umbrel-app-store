package packages

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type Package struct {
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	Repo        string  `json:"repo"`   // core, extra, multilib, aur
	Source      string  `json:"source"` // pacman, aur
	Description string  `json:"description"`
	Votes       int     `json:"votes,omitempty"`
	Popularity  float64 `json:"popularity,omitempty"`
}

type SearchResult struct {
	Query   string    `json:"query"`
	Source  string    `json:"source"`
	Results []Package `json:"results"`
	Errors  []string  `json:"errors,omitempty"`
}

type Client struct {
	http  *http.Client
	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	at   time.Time
	data SearchResult
}

func NewClient() *Client {
	return &Client{
		http:  &http.Client{Timeout: 7 * time.Second},
		cache: map[string]cacheEntry{},
	}
}

func (c *Client) Search(ctx context.Context, query, source string) SearchResult {
	q := strings.TrimSpace(query)
	src := strings.ToLower(strings.TrimSpace(source))
	if src != "pacman" && src != "aur" {
		src = "all"
	}
	res := SearchResult{Query: q, Source: src, Results: []Package{}}
	if len(q) < 2 {
		return res
	}

	key := src + ":" + strings.ToLower(q)
	c.mu.Lock()
	if e, ok := c.cache[key]; ok && time.Since(e.at) < 5*time.Minute {
		c.mu.Unlock()
		return e.data
	}
	c.mu.Unlock()

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		pacList []Package
		aurList []Package
	)

	if src == "all" || src == "pacman" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := c.searchPacman(ctx, q)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				res.Errors = append(res.Errors, "pacman: "+err.Error())
				return
			}
			pacList = items
		}()
	}

	if src == "all" || src == "aur" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := c.searchAUR(ctx, q)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				res.Errors = append(res.Errors, "aur: "+err.Error())
				return
			}
			aurList = items
		}()
	}

	wg.Wait()

	ql := strings.ToLower(q)
	score := func(p Package) int {
		nl := strings.ToLower(p.Name)
		s := 0
		if nl == ql {
			s += 1000
		} else if strings.HasPrefix(nl, ql) {
			s += 500
		} else if strings.Contains(nl, ql) {
			s += 200
		}
		if p.Source == "pacman" {
			s += 80
		}
		if p.Votes > 0 {
			v := p.Votes
			if v > 150 {
				v = 150
			}
			s += v
		}
		return s
	}

	combined := make([]Package, 0, len(pacList)+len(aurList))
	combined = append(combined, pacList...)
	combined = append(combined, aurList...)
	sort.Slice(combined, func(i, j int) bool {
		si, sj := score(combined[i]), score(combined[j])
		if si != sj {
			return si > sj
		}
		return combined[i].Name < combined[j].Name
	})
	if len(combined) > 50 {
		combined = combined[:50]
	}
	res.Results = combined

	if len(res.Errors) == 0 {
		c.mu.Lock()
		c.cache[key] = cacheEntry{at: time.Now(), data: res}
		c.mu.Unlock()
	}
	return res
}

func (c *Client) searchPacman(ctx context.Context, q string) ([]Package, error) {
	u := "https://archlinux.org/packages/search/json/?q=" + url.QueryEscape(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "devdeck/0.2")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Results []struct {
			PkgName string `json:"pkgname"`
			PkgVer  string `json:"pkgver"`
			PkgRel  string `json:"pkgrel"`
			Repo    string `json:"repo"`
			Arch    string `json:"arch"`
			PkgDesc string `json:"pkgdesc"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	out := make([]Package, 0, 30)
	for _, r := range payload.Results {
		if r.Arch != "x86_64" && r.Arch != "any" {
			continue
		}
		if seen[r.PkgName] {
			continue
		}
		seen[r.PkgName] = true
		ver := r.PkgVer
		if r.PkgRel != "" {
			ver = ver + "-" + r.PkgRel
		}
		out = append(out, Package{
			Name:        r.PkgName,
			Version:     ver,
			Repo:        r.Repo,
			Source:      "pacman",
			Description: r.PkgDesc,
		})
		if len(out) >= 35 {
			break
		}
	}
	return out, nil
}

func (c *Client) searchAUR(ctx context.Context, q string) ([]Package, error) {
	u := "https://aur.archlinux.org/rpc/v5/search/" + url.PathEscape(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "devdeck/0.2")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Type    string `json:"type"`
		Error   string `json:"error"`
		Results []struct {
			Name        string  `json:"Name"`
			Version     string  `json:"Version"`
			Description string  `json:"Description"`
			NumVotes    int     `json:"NumVotes"`
			Popularity  float64 `json:"Popularity"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Type == "error" {
		return nil, fmt.Errorf("%s", payload.Error)
	}

	sort.Slice(payload.Results, func(i, j int) bool {
		if payload.Results[i].NumVotes != payload.Results[j].NumVotes {
			return payload.Results[i].NumVotes > payload.Results[j].NumVotes
		}
		return payload.Results[i].Popularity > payload.Results[j].Popularity
	})

	out := make([]Package, 0, 25)
	for _, r := range payload.Results {
		out = append(out, Package{
			Name:        r.Name,
			Version:     r.Version,
			Repo:        "aur",
			Source:      "aur",
			Description: r.Description,
			Votes:       r.NumVotes,
			Popularity:  r.Popularity,
		})
		if len(out) >= 25 {
			break
		}
	}
	return out, nil
}

package newznab

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

// ReadRSS reads the exact owner-configured feed URL, without adding API
// parameters, discovering capabilities or fetching any release payload.
// The normal indexer egress, proxy, host guard and request budget still apply.
func (c *Client) ReadRSS(ctx context.Context) ([]core.Release, error) {
	cfg := c.Config()
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, fmt.Errorf("invalid RSS URL")
	}
	if !cfg.Enabled {
		return nil, fmt.Errorf("RSS source disabled")
	}
	ctx = core.WithIndexerPurpose(ctx, core.IndexerPurposeFeed)
	rs, err := c.guardSearch(ctx, cfg.URL, true, defaultHTTPTimeout, func(ctx context.Context) ([]core.Release, error) {
		if err := c.reserve(ctx, "hit"); err != nil {
			return nil, err
		}
		body, err := c.get(ctx, c.guarded, cfg.URL, 5<<20, c.clientIdentity())
		if err != nil {
			return nil, fmt.Errorf("RSS request failed")
		}
		// Reject HTML and unrelated XML instead of publishing an empty catalogue.
		if !strings.Contains(strings.ToLower(string(body)), "<rss") {
			return nil, fmt.Errorf("RSS 2.0 feed expected")
		}
		out, err := parseXMLFeed(body, cfg.Name)
		if err != nil {
			return nil, fmt.Errorf("invalid RSS feed")
		}
		var feed struct {
			XMLName xml.Name `xml:"rss"`
			Channel *struct {
				Items []struct {
					Enclosure struct {
						URL  string `xml:"url,attr"`
						Type string `xml:"type,attr"`
					} `xml:"enclosure"`
				} `xml:"item"`
			} `xml:"channel"`
		}

		dec := xml.NewDecoder(bytes.NewReader(body))
		dec.Strict = false
		if dec.Decode(&feed) != nil || feed.Channel == nil {
			return nil, fmt.Errorf("invalid RSS feed")
		}
		downloads := map[string]bool{}
		for _, item := range feed.Channel.Items {
			mime := strings.ToLower(item.Enclosure.Type)
			if strings.Contains(mime, "nzb") || strings.Contains(mime, "bittorrent") {
				downloads[item.Enclosure.URL] = true
			}
		}
		for i := range out {
			u, _ := url.Parse(out[i].NZBURL)
			torrentFile := u != nil && strings.HasSuffix(strings.ToLower(u.Path), ".torrent")
			if !downloads[out[i].NZBURL] && !looksLikeNZBDownload(out[i].NZBURL) && !torrentFile {
				out[i].NZBURL = ""
			}
			if torrentFile {
				out[i].Protocol = core.ProtocolTorrent
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, fmt.Errorf("RSS source unavailable")
	}
	for i := range rs {
		if rs[i].Protocol == "" {
			rs[i].Protocol = core.ProtocolUsenet
		}
		if cfg.Protocol == core.ProtocolTorrent {
			rs[i].Protocol = core.ProtocolTorrent
		}
	}
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].PubDate.After(rs[j].PubDate) })
	if len(rs) > 500 {
		rs = rs[:500]
	}
	return c.feedReleases(rs), nil
}

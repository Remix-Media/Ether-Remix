package stremio

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// LibnupAccountStreams uses the account-item route exposed by the personal
// Libnup manifest. Its actual library IDs are libnup:<item UUID>. Resource
// declarations are checked on every resolution; no catalogue/IMDb assumption
// is substituted for an account item.
func LibnupAccountStreams(ctx context.Context, client *http.Client, manifestURL, itemID string) ([]Stream, error) {
	if len(itemID) != 36 || strings.ContainsAny(itemID, "/\\?#:") {
		return nil, errors.New("stremio: invalid Libnup item id")
	}
	m, err := FetchManifest(ctx, client, manifestURL)
	if err != nil {
		return nil, err
	}
	id := "libnup:" + itemID
	if !m.Serves(ResourceStream, TypeMovie) || !m.TakesID(ResourceStream, TypeMovie, id) {
		return nil, errors.New("stremio: manifest does not expose Libnup account streams")
	}
	base, err := BaseURL(manifestURL)
	if err != nil {
		return nil, err
	}
	var ans struct {
		Streams []Stream `json:"streams"`
	}
	if err = getJSON(ctx, client, base, Route(ResourceStream, TypeMovie, id, nil), maxStreams, &ans); err != nil {
		return nil, err
	}
	return ans.Streams, nil
}

package core

import "context"

type torrentUploadKey struct{}

// WithTorrentUpload explicitly opts into retrieving source metainfo for a
// native remote downloader. Ordinary FetchNZB behavior remains unchanged.
func WithTorrentUpload(ctx context.Context) context.Context {
	return context.WithValue(ctx, torrentUploadKey{}, true)
}
func TorrentUpload(ctx context.Context) bool { v, _ := ctx.Value(torrentUploadKey{}).(bool); return v }

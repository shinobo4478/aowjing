package generate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// falRestBase is fal's REST host, which hands out upload addresses on its CDN.
const falRestBase = "https://rest.fal.ai"

// upload puts bytes on fal's CDN and returns a public https link to them, for inputs a model
// will not take as a base64 data URI (a lip-sync model's audio_url: fal answered a data URI
// with a 422 file_download_error, 2026-11-29; a picture as a data URI was accepted).
//
// fal's docs do not describe this REST flow (only its client libraries do), so it was checked
// by hand on 2026-11-29: POST {rest}/storage/upload/initiate?storage_type=fal-cdn-v3 with
// {"file_name","content_type"} and the API key answers {"file_url","upload_url"}; PUT the bytes
// to upload_url (no key needed, only the content type); file_url then serves the same bytes
// publicly. How long the file is kept is not documented. The call spends nothing.
func (c *falClient) upload(ctx context.Context, name, contentType string, data []byte) (string, error) {
	base := c.restBase
	if base == "" {
		base = falRestBase
	}
	body, err := json.Marshal(map[string]string{"file_name": name, "content_type": contentType})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		base+"/storage/upload/initiate?storage_type=fal-cdn-v3", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Key "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	var init struct {
		FileURL   string `json:"file_url"`
		UploadURL string `json:"upload_url"`
	}
	if err := c.do(req, &init); err != nil {
		return "", fmt.Errorf("fal upload: %w", err)
	}
	if init.FileURL == "" || init.UploadURL == "" {
		return "", errors.New("fal upload: missing file_url/upload_url in reply")
	}

	put, err := http.NewRequestWithContext(ctx, http.MethodPut, init.UploadURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	put.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(put)
	if err != nil {
		return "", fmt.Errorf("fal upload: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return "", fmt.Errorf("fal upload: http %d: %s", resp.StatusCode, bytes.TrimSpace(snippet))
	}
	return init.FileURL, nil
}

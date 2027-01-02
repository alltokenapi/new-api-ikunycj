package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/abema/go-mp4"
)

const videoProbeChunk = 64 << 10
const videoProbeMaxSize = 100 << 20

// ReferenceVideoDuration reads bounded MP4/MOV metadata through the protected fetch client.
func ReferenceVideoDuration(ctx context.Context, url string) (float64, error) {
	if !system_setting.GetFetchSetting().EnableSSRFProtection {
		return 0, fmt.Errorf("protected media fetch is disabled")
	}
	if err := ValidateSSRFProtectedFetchURL(url); err != nil {
		return 0, fmt.Errorf("reference video URL is not allowed")
	}
	protectedClient := GetSSRFProtectedHTTPClient()
	if protectedClient == nil {
		return 0, fmt.Errorf("protected media client is unavailable")
	}
	client := *protectedClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return probeVideoDuration(ctx, &client, url)
}

func probeVideoDuration(ctx context.Context, client *http.Client, url string) (float64, error) {
	reader := &videoRangeReader{ctx: ctx, client: client, url: url, blocks: make(map[int64][]byte)}
	if err := reader.fetch(0); err != nil {
		return 0, err
	}
	boxes, err := mp4.ExtractBoxesWithPayload(reader, nil, []mp4.BoxPath{
		{mp4.BoxTypeMoov(), mp4.BoxTypeMvhd()},
		{mp4.BoxTypeMoov(), mp4.BoxTypeTrak(), mp4.BoxTypeMdia(), mp4.BoxTypeHdlr()},
	})
	if err != nil {
		return 0, fmt.Errorf("could not parse video metadata")
	}
	var duration float64
	video := false
	for _, box := range boxes {
		switch b := box.Payload.(type) {
		case *mp4.Mvhd:
			if b.Timescale != 0 {
				duration = float64(b.GetDuration()) / float64(b.Timescale)
			}
		case *mp4.Hdlr:
			video = video || string(b.HandlerType[:]) == "vide"
		}
	}
	if !video || duration <= 0 || duration > 30 {
		return 0, fmt.Errorf("expected an MP4 or MOV video no longer than 30 seconds")
	}
	return duration, nil
}

type videoRangeReader struct {
	ctx          context.Context
	client       *http.Client
	url          string
	size, offset int64
	blocks       map[int64][]byte
}

func (r *videoRangeReader) fetch(start int64) error {
	if len(r.blocks) >= 16 {
		return fmt.Errorf("video metadata read limit exceeded")
	}
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return fmt.Errorf("invalid media URL")
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+videoProbeChunk-1))
	req.Header.Set("Accept-Encoding", "identity")
	res, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("could not fetch video metadata")
	}
	defer res.Body.Close()
	var first, last, total int64
	switch {
	case res.StatusCode == http.StatusPartialContent:
		n, err := fmt.Sscanf(strings.TrimSpace(res.Header.Get("Content-Range")), "bytes %d-%d/%d", &first, &last, &total)
		if err != nil || n != 3 || first != start || last < first || last >= total || last-first >= videoProbeChunk ||
			(r.size != 0 && r.size != total) {
			return fmt.Errorf("invalid media byte range")
		}
	case res.StatusCode == http.StatusOK && start == 0 && res.ContentLength > 0 && res.ContentLength <= videoProbeChunk:
		total, last = res.ContentLength, res.ContentLength-1
	default:
		return fmt.Errorf("video URL must expose readable byte ranges")
	}
	if total > videoProbeMaxSize {
		return fmt.Errorf("video exceeds 100 MiB")
	}
	payload, err := io.ReadAll(io.LimitReader(res.Body, videoProbeChunk+1))
	if err != nil || int64(len(payload)) != last-first+1 {
		return fmt.Errorf("incomplete media byte range")
	}
	r.size = total
	r.blocks[start] = payload
	return nil
}

func (r *videoRangeReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.offset >= r.size {
		return 0, io.EOF
	}
	start := r.offset / videoProbeChunk * videoProbeChunk
	if _, ok := r.blocks[start]; !ok {
		if err := r.fetch(start); err != nil {
			return 0, err
		}
	}
	block := r.blocks[start]
	inBlock := r.offset - start
	if inBlock >= int64(len(block)) {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, block[inBlock:])
	r.offset += int64(n)
	return n, nil
}

func (r *videoRangeReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		offset += r.size
	default:
		return 0, fmt.Errorf("invalid seek origin")
	}
	if offset < 0 || offset > r.size {
		return 0, fmt.Errorf("invalid media offset")
	}
	r.offset = offset
	return offset, nil
}

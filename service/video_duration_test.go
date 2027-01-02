package service

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/abema/go-mp4"
	"github.com/stretchr/testify/require"
)

func TestProbeVideoDurationWithMetadataAfterMedia(t *testing.T) {
	box := func(kind string, body []byte) []byte {
		var b bytes.Buffer
		require.NoError(t, binary.Write(&b, binary.BigEndian, uint32(len(body)+8)))
		b.WriteString(kind)
		b.Write(body)
		return b.Bytes()
	}
	var header bytes.Buffer
	_, err := mp4.Marshal(&header, &mp4.Mvhd{Timescale: 1000, DurationV0: 4250}, mp4.Context{})
	require.NoError(t, err)
	var track bytes.Buffer
	_, err = mp4.Marshal(&track, &mp4.Hdlr{HandlerType: [4]byte{'v', 'i', 'd', 'e'}}, mp4.Context{})
	require.NoError(t, err)

	metadata := append(box("mvhd", header.Bytes()), box("trak", box("mdia", box("hdlr", track.Bytes())))...)
	file := append(box("mdat", make([]byte, videoProbeChunk+100)), box("moov", metadata)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NotEmpty(t, r.Header.Get("Range"))
		http.ServeContent(w, r, "video.mp4", time.Time{}, bytes.NewReader(file))
	}))
	defer server.Close()

	duration, err := probeVideoDuration(t.Context(), server.Client(), server.URL)
	require.NoError(t, err)
	require.Equal(t, 4.25, duration)
}

func TestWanCompletedVideoSeconds(t *testing.T) {
	for _, tc := range []struct {
		payload          string
		measured, billed float64
		valid            bool
	}{
		{`{"usage":{"input_video_duration":5.04,"output_video_duration":2.04}}`, 5.042, 7.08, true},
		{`{"usage":{"output_video_duration":2}}`, 5.042, 7.042, true},
		{`{"usage":{"input_video_duration":5,"output_video_duration":2}}`, 0, 2, true},
		{`{"usage":{"duration":2}}`, 5, 0, false},
		{`{"usage":{"input_video_duration":16,"output_video_duration":20}}`, 5, 0, false},
	} {
		got, ok := wanCompletedVideoSeconds([]byte(tc.payload), tc.measured)
		require.Equal(t, tc.valid, ok)
		require.InDelta(t, tc.billed, got, 1e-10)
	}
}

func TestVideoUsageSettlement(t *testing.T) {
	for _, tc := range []struct {
		usage string
		rates relaycommon.VideoRates
		want  float64
	}{
		{`{"completion_tokens":100000}`, relaycommon.VideoRates{VideoTokenUSDPerMillion: 10.7}, 1.07},
		{`{"completion_tokens":100000}`, relaycommon.VideoRates{VideoTokenUSDPerMillion: 7}, 0.7},
		{`{"completion_tokens":20000001}`, relaycommon.VideoRates{VideoTokenUSDPerMillion: 10.7}, 0},
		{`{"completion_tokens":-1}`, relaycommon.VideoRates{VideoTokenUSDPerMillion: 10.7}, 0},
		{`{"input_video_duration":4.5,"output_video_duration":5}`, relaycommon.VideoRates{VideoSecondUSD: 0.1, ReferenceVideoSeconds: 4.25}, 0.95},
		{`{"served_model":"wan3.0-video","output_video_duration":2}`, relaycommon.VideoRates{VideoSecondUSD: 0.068, VideoStandardSecondUSD: 0.05}, 0.10},
		{`{"served_model":"wan3.0-video-prime","output_video_duration":2}`, relaycommon.VideoRates{VideoSecondUSD: 0.068, VideoStandardSecondUSD: 0.05}, 0.136},
		{`{}`, relaycommon.VideoRates{VideoSecondUSD: 0.1}, 0},
	} {
		amount, ok := completedVideoUSD([]byte(`{"usage":`+tc.usage+`}`), tc.rates)
		require.Equal(t, tc.want > 0, ok)
		require.InDelta(t, tc.want, amount, 1e-9)
	}
}

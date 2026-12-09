//go:build integration

package internal_transformer

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/utils"
)

// TestSTTGnaniPrismaLive streams the repository speech fixture through the same
// transformer factory and packet interface used by a Rapida assistant.
func TestSTTGnaniPrismaLive(t *testing.T) {
	config := testutil.LoadConfig(t).STTProvider(t, "gnani")
	cred := testutil.BuildCredential(config.Credential)
	audio := testutil.LoadSpeechPCM(t, "hello_world.pcm")
	for _, tc := range []struct{ model, language string }{
		{"prisma-v2.5", "en-IN"}, {"prisma-v3.0", "indic-auto"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			collector := testutil.NewPacketCollector()
			stt, err := NewSpeechToText(WithContext(ctx), WithProvider("gnani"), WithCredential(cred),
				WithOnPacket(collector.OnPacket), WithOptions(utils.Option{"listen.model": tc.model, "listen.language": tc.language}))
			require.NoError(t, err)
			require.NoError(t, stt.Initialize())
			defer func() { require.NoError(t, stt.Close(ctx)) }()
			turns := []string{"first", "second"}
			for _, id := range turns {
				require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextStartPacket{ContextID: id}))
				for _, chunk := range testutil.ChunkAudio(audio, testutil.FrameSize) {
					require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextAudioPacket{ContextID: id, Audio: chunk}))
					time.Sleep(testutil.FrameDuration * time.Millisecond) // Match Rapida's microphone cadence.
				}
				require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextEndPacket{ContextID: id}))
			}
			text := func() map[string]string {
				byTurn := make(map[string]string)
				for _, final := range collector.FinalTranscripts() {
					require.Equal(t, "en-IN", final.Language)
					byTurn[final.ContextID] += " " + strings.ToLower(final.Script)
				}
				return byTurn
			}
			collector.WaitFor(t, 8*time.Second, "a transcript for each turn", func() bool {
				byTurn := text()
				return byTurn[turns[0]] != "" && byTurn[turns[1]] != ""
			})
			for id, transcript := range text() {
				require.Contains(t, turns, id)
				require.Contains(t, transcript, "hello")
				require.Contains(t, transcript, "world")
				t.Logf("%s transcribed %s as %q", tc.model, id, strings.TrimSpace(transcript))
			}
		})
	}
}

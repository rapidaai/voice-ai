package adapter_internal

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"

	adapter_channel "github.com/rapidaai/api/assistant-api/internal/adapters/channel"
	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
)

func TestTimbreReplacementWithFullOutputQueue(t *testing.T) {
	for _, route := range []string{"egress", "background"} {
		t.Run(route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				session := t.Context()
				stream, disconnect := context.WithCancel(session)
				defer disconnect()
				bus := adapter_channel.NewRequestorChannels()
				handler := requestorDispatchHandler{r: &genericRequestor{channels: bus, sessionCtx: session}}
				credential := testutil.BuildCredential(map[string]string{"key": "test-key"})
				tts, err := handler.newTextToSpeech(stream, "gnani", credential, nil)
				require.NoError(t, err)
				require.NoError(t, tts.Initialize())

				queue := bus.EgressChannel()
				flush := bus.FlushEgressMatching
				if route == "background" {
					queue, flush = bus.BackgroundChannel(), bus.FlushBackgroundMatching
				}
				const queued, first, next = "already queued", "retiring turn", "replacement turn"
				for range queue.Capacity() {
					_, err = queue.Send(session, adapter_channel.Envelope{Ctx: session, Pkt: internal_type.TextToSpeechEndPacket{ContextID: queued}})
					require.NoError(t, err)
				}
				t.Cleanup(func() {
					queue.Drain()
					require.NoError(t, tts.Close(context.Background()))
				})

				// An empty turn publishes an end and an event, without a provider request.
				require.NoError(t, tts.Transform(session, internal_type.TextToSpeechDonePacket{ContextID: first}))
				synctest.Wait()
				replaced := make(chan error, 1)
				go func() { replaced <- tts.Transform(session, internal_type.TextToSpeechDonePacket{ContextID: next}) }()
				synctest.Wait()
				select {
				case err = <-replaced:
					require.NoError(t, err)
				default:
					t.Fatal("turn replacement is waiting for the dispatcher to drain its own queue")
				}
				flush(func(p internal_type.Packet) bool { return p.ContextId() == queued })
				synctest.Wait()
				disconnect()
				require.Equal(t, 1, queue.Len(), "only the replacement turn should have reached this queue")
				envelope, err := queue.Receive(session)
				require.NoError(t, err)
				require.Equal(t, next, envelope.Pkt.ContextId())
				require.Same(t, session, envelope.Ctx)
				require.NoError(t, envelope.Ctx.Err(), "ending a turn must leave its accepted output usable")
			})
		})
	}
}

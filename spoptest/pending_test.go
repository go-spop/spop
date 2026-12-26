// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/frametest"
)

func TestClientAnswersInAnyOrder(t *testing.T) {
	testCases := []struct {
		name string
		have []uint64
	}{
		{"ShouldMatchAnswersInOrder", []uint64{1, 2, 3}},
		{"ShouldMatchAnswersInReverse", []uint64{3, 2, 1}},
		{"ShouldMatchAnswersMixed", []uint64{2, 3, 1}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c, agent := newTestClient(t)

			go func() {
				for range tc.have {
					read(t, agent)
				}

				for _, stream := range tc.have {
					ack(t, agent, stream, 1, spop.NewSetVar(spop.ScopeTransaction, "stream", stream))
				}
			}()

			pending := make([]*Pending, 0, len(tc.have))

			for stream := uint64(1); stream <= uint64(len(tc.have)); stream++ {
				p, err := c.Start(t.Context(), stream, 1, nil)
				require.NoError(t, err)

				pending = append(pending, p)
			}

			for i, p := range pending {
				actual, err := p.Wait(t.Context())
				require.NoError(t, err)

				assert.Equal(t, []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "stream", uint64(i+1))}, actual)
			}
		})
	}
}

func TestClientPipelinesWithAgent(t *testing.T) {
	both := make(chan struct{})
	waiting := make(chan struct{}, 2)

	c := NewClient(connect(t, func(ctx context.Context, req *spop.Request) error {
		waiting <- struct{}{}

		select {
		case <-both:
		case <-ctx.Done():
			return context.Cause(ctx)
		}

		req.Actions.SetVar(spop.ScopeTransaction, "stream", req.StreamID)

		return nil
	}), WithCapabilities("pipelining"))

	require.NoError(t, c.Hello(t.Context()))

	first, err := c.Start(t.Context(), 1, 1, nil)
	require.NoError(t, err)

	second, err := c.Start(t.Context(), 2, 1, nil)
	require.NoError(t, err)

	<-waiting
	<-waiting
	close(both)

	actual, err := second.Wait(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "stream", uint64(2))}, actual)

	actual, err = first.Wait(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "stream", uint64(1))}, actual)

	require.NoError(t, c.Disconnect(t.Context()))
}

func TestClientGivesUpWithItsContext(t *testing.T) {
	cause := errors.New("the stream is gone")

	testCases := []struct {
		name     string
		have     func(t *testing.T) context.Context
		expected error
	}{
		{"ShouldReturnDeadline", func(t *testing.T) context.Context {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
			t.Cleanup(cancel)

			return ctx
		}, context.DeadlineExceeded},
		{"ShouldReturnCancellation", func(t *testing.T) context.Context {
			ctx, cancel := context.WithCancel(t.Context())

			time.AfterFunc(20*time.Millisecond, cancel)

			return ctx
		}, context.Canceled},
		{"ShouldReturnCause", func(t *testing.T) context.Context {
			ctx, cancel := context.WithCancelCause(t.Context())

			time.AfterFunc(20*time.Millisecond, func() { cancel(cause) })

			return ctx
		}, cause},
	}

	for _, tc := range testCases {
		t.Run(tc.name+"/WhileWaitingForHello", func(t *testing.T) {
			c, agent := newTestClient(t)

			go read(t, agent)

			assert.ErrorIs(t, c.Hello(tc.have(t)), tc.expected)
		})

		t.Run(tc.name+"/WhileWaitingForAck", func(t *testing.T) {
			c, agent := newTestClient(t)

			go read(t, agent)

			actual, err := c.Send(tc.have(t), 1, 1, nil)

			assert.Nil(t, actual)
			assert.ErrorIs(t, err, tc.expected)
		})

		t.Run(tc.name+"/WhileWaitingForDisconnect", func(t *testing.T) {
			c, agent := newTestClient(t)

			go read(t, agent)

			assert.ErrorIs(t, c.Disconnect(tc.have(t)), tc.expected)
		})

		t.Run(tc.name+"/WhileWriting", func(t *testing.T) {
			c, _ := newTestClient(t)

			actual, err := c.Send(tc.have(t), 1, 1, nil)

			assert.Nil(t, actual)
			require.ErrorIs(t, err, tc.expected)

			_, err = c.Send(t.Context(), 2, 1, nil)

			assert.ErrorIs(t, err, tc.expected)
		})
	}
}

func TestClientDoesNotSendWithAContextThatIsDone(t *testing.T) {
	c, agent := newTestClient(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := c.Send(ctx, 1, 1, nil)
	require.ErrorIs(t, err, context.Canceled)

	go func() {
		read(t, agent)
		ack(t, agent, 1, 1)
	}()

	actual, err := c.Send(t.Context(), 1, 1, nil)

	require.NoError(t, err)
	assert.Empty(t, actual)
}

func TestClientWaitsAgainForAnAnswer(t *testing.T) {
	c, agent := newTestClient(t)

	answer := make(chan struct{})

	go func() {
		read(t, agent)

		<-answer

		ack(t, agent, 4, 2, spop.NewUnsetVar(spop.ScopeSession, "old"))
	}()

	p, err := c.Start(t.Context(), 4, 2, nil)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	_, err = p.Wait(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	_, err = c.Start(t.Context(), 4, 2, nil)
	require.ErrorIs(t, err, ErrInFlight)

	close(answer)

	actual, err := p.Wait(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []spop.Action{spop.NewUnsetVar(spop.ScopeSession, "old")}, actual)
}

func TestClientUnexpectedFrame(t *testing.T) {
	testCases := []struct {
		name     string
		hello    bool
		have     func(t *testing.T, agent net.Conn)
		expected string
	}{
		{
			"ShouldRefuseAckOfOtherStream", false,
			func(t *testing.T, agent net.Conn) { ack(t, agent, 2, 1) },
			"spoptest: unexpected frame: an ACK for stream 2 frame 1, which no NOTIFY waits for",
		},
		{
			"ShouldRefuseAckOfOtherFrame", false,
			func(t *testing.T, agent net.Conn) { ack(t, agent, 1, 2) },
			"spoptest: unexpected frame: an ACK for stream 1 frame 2, which no NOTIFY waits for",
		},
		{
			"ShouldRefuseHelloInPlaceOfAck", false,
			func(t *testing.T, agent net.Conn) { write(t, agent, frame.TypeAgentHello, 0, 0) },
			"spoptest: unexpected frame: type 101",
		},
		{
			"ShouldRefuseAckInPlaceOfHello", true,
			func(t *testing.T, agent net.Conn) { ack(t, agent, 0, 0) },
			"spoptest: unexpected frame: type 103 in place of the AGENT-HELLO",
		},
		{
			"ShouldRefuseHelloOfAStream", true,
			func(t *testing.T, agent net.Conn) { write(t, agent, frame.TypeAgentHello, 1, 0) },
			"spoptest: unexpected frame: the AGENT-HELLO is for stream 1 frame 0",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c, agent := newTestClient(t)

			go func() {
				read(t, agent)
				tc.have(t, agent)
			}()

			var err error

			if tc.hello {
				err = c.Hello(t.Context())
			} else {
				_, err = c.Send(t.Context(), 1, 1, nil)
			}

			require.ErrorIs(t, err, ErrUnexpectedFrame)
			assert.EqualError(t, err, tc.expected)
		})
	}
}

func TestClientDisconnectWithPendingRequests(t *testing.T) {
	c, agent := newTestClient(t)

	go func() {
		read(t, agent)
		read(t, agent)
		read(t, agent)

		ack(t, agent, 1, 1, spop.NewSetVar(spop.ScopeTransaction, "allow", true))

		reply := frame.NewFrame()
		reply.Type = frame.TypeAgentDisconnect
		frametest.Add(reply, "status-code", uint32(0))
		frametest.Add(reply, "message", "normal")

		_, err := reply.Encode(agent)
		assert.NoError(t, err)
	}()

	answered, err := c.Start(t.Context(), 1, 1, nil)
	require.NoError(t, err)

	unanswered, err := c.Start(t.Context(), 2, 1, nil)
	require.NoError(t, err)

	require.NoError(t, c.Disconnect(t.Context()))

	actual, err := answered.Wait(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "allow", true)}, actual)

	actual, err = unanswered.Wait(t.Context())

	assert.Nil(t, actual)
	assert.Equal(t, &spop.DisconnectError{Status: spop.StatusNormal, Message: "normal"}, err)

	_, err = c.Send(t.Context(), 3, 1, nil)

	assert.Equal(t, &spop.DisconnectError{Status: spop.StatusNormal, Message: "normal"}, err)
}

func TestClientKeepsTheGreetingOfTheFirstHello(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, agent := newTestClient(t)

		first := make(chan error, 1)
		go func() { first <- c.Hello(t.Context()) }()

		read(t, agent)

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		require.ErrorIs(t, c.Hello(ctx), context.Canceled)
		require.ErrorIs(t, c.Hello(t.Context()), ErrInFlight)

		reply := frame.NewFrame()
		reply.Type = frame.TypeAgentHello
		frametest.Add(reply, "version", "2.0")
		frametest.Add(reply, "max-frame-size", uint32(1024))
		frametest.Add(reply, "capabilities", "")

		_, err := reply.Encode(agent)
		require.NoError(t, err)

		synctest.Wait()

		require.Len(t, first, 1)
		assert.NoError(t, <-first)
	})
}

func TestClientGivesUpWhileAnotherWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, agent := newTestClient(t)

		first := make(chan error, 1)

		go func() {
			_, err := c.Send(t.Context(), 1, 1, nil)
			first <- err
		}()

		synctest.Wait()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		second := make(chan error, 1)

		go func() {
			_, err := c.Send(ctx, 2, 1, nil)
			second <- err
		}()

		time.Sleep(2 * time.Second)
		synctest.Wait()

		assert.Len(t, second, 1)
		assert.Empty(t, first)

		read(t, agent)
		ack(t, agent, 1, 1)

		assert.NoError(t, <-first)
		assert.ErrorIs(t, <-second, context.DeadlineExceeded)

		go func() {
			read(t, agent)
			ack(t, agent, 2, 1)
		}()

		_, err := c.Send(t.Context(), 2, 1, nil)
		assert.NoError(t, err)
	})
}

func TestClientDisconnectEndsAWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, agent := newTestClient(t)

		go read(t, agent)

		_, err := c.Start(t.Context(), 1, 1, nil)
		require.NoError(t, err)

		writing := make(chan error, 2)

		for stream := range uint64(2) {
			go func() {
				_, err := c.Start(t.Context(), stream+2, 1, nil)
				writing <- err
			}()
		}

		synctest.Wait()

		disconnect := frame.NewFrame()
		disconnect.Type = frame.TypeAgentDisconnect
		frametest.Add(disconnect, "status-code", uint32(spop.StatusTooBig))
		frametest.Add(disconnect, "message", "too big")

		_, err = disconnect.Encode(agent)
		require.NoError(t, err)

		synctest.Wait()

		expected := &spop.DisconnectError{Status: spop.StatusTooBig, Message: "too big"}

		if assert.Len(t, writing, 2) {
			assert.Equal(t, expected, <-writing)
			assert.Equal(t, expected, <-writing)
		}

		_, err = c.Send(t.Context(), 1, 1, nil)
		assert.Equal(t, expected, err)

		require.NoError(t, agent.Close())
	})
}

func TestClientRefusesAckOfARequestThatWaitsToBeSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, agent := newTestClient(t)

		results := make(chan error, 2)

		for stream := range uint64(2) {
			go func() {
				_, err := c.Send(t.Context(), stream+1, 1, nil)
				results <- err
			}()

			synctest.Wait()
		}

		ack(t, agent, 2, 1)

		synctest.Wait()

		if assert.Len(t, results, 2) {
			assert.ErrorIs(t, <-results, ErrUnexpectedFrame)
			assert.ErrorIs(t, <-results, ErrUnexpectedFrame)
		}

		require.NoError(t, agent.Close())
	})
}

func TestClientTakesNoAnswerOnceItFailed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, agent := newTestClient(t)

		go read(t, agent)

		p, err := c.Start(t.Context(), 1, 1, nil)
		require.NoError(t, err)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, err = c.Start(ctx, 2, 1, nil)
		require.ErrorIs(t, err, context.DeadlineExceeded)

		ack(t, agent, 1, 1)

		synctest.Wait()

		_, err = p.Wait(t.Context())
		assert.ErrorIs(t, err, context.DeadlineExceeded)

		_, err = c.Start(t.Context(), 1, 1, nil)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

func TestClientClose(t *testing.T) {
	testCases := []struct {
		name     string
		have     bool
		expected error
	}{
		{"ShouldCloseBeforeAnythingIsSent", false, nil},
		{"ShouldFailPendingRequest", true, io.ErrClosedPipe},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c, agent := newTestClient(t)

			var p *Pending

			if tc.have {
				go read(t, agent)

				var err error

				p, err = c.Start(t.Context(), 1, 1, nil)
				require.NoError(t, err)
			}

			require.NoError(t, c.Close())

			if p == nil {
				return
			}

			actual, err := p.Wait(t.Context())

			assert.Nil(t, actual)
			assert.ErrorIs(t, err, tc.expected)
		})
	}
}

func ack(t *testing.T, agent net.Conn, streamID, frameID uint64, actions ...spop.Action) {
	t.Helper()

	f := frame.NewFrame()

	f.Type = frame.TypeAgentAck
	f.StreamID, f.FrameID = streamID, frameID

	frametest.SetActions(f, actions...)

	_, err := f.Encode(agent)
	assert.NoError(t, err)
}

func write(t *testing.T, agent net.Conn, frameType frame.Type, streamID, frameID uint64) {
	t.Helper()

	f := frame.NewFrame()

	f.Type = frameType
	f.StreamID, f.FrameID = streamID, frameID

	_, err := f.Encode(agent)
	assert.NoError(t, err)
}

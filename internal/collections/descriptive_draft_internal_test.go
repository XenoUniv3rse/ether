package collections

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

type gatedDraftAgent struct {
	started chan context.Context
	release chan struct{}
}

func (g gatedDraftAgent) DescribeCollectionAvailable() bool { return true }
func (g gatedDraftAgent) DescribeCollection(ctx context.Context, _ string) (*core.CollectionSpec, error) {
	g.started <- ctx
	select {
	case <-g.release:
		return &core.CollectionSpec{Name: "Shared draft"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestSharedDescriptiveDraftSurvivesUntilLastSubscriberLeaves(t *testing.T) {
	for _, leaveLast := range []bool{false, true} {
		t.Run(map[bool]string{false: "finish", true: "cancel"}[leaveLast], func(t *testing.T) {
			agent := gatedDraftAgent{started: make(chan context.Context, 1), release: make(chan struct{})}
			s := &Service{now: time.Now}
			s.SetDescribeAgent(agent)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			first, cancelFirst := context.WithCancel(ctx)
			defer cancelFirst()
			second, cancelSecond := context.WithCancel(ctx)
			defer cancelSecond()
			run := func(ctx context.Context) <-chan error {
				done := make(chan error, 1)
				go func() {
					_, err := s.describeSpec(ctx, "query", "Query", func(*core.CollectionSpec, []core.Title) {})
					done <- err
				}()
				return done
			}
			firstDone := run(first)
			var draftCtx context.Context
			select {
			case draftCtx = <-agent.started:
			case <-ctx.Done():
				t.Fatal("draft did not start")
			}
			secondDone := run(second)
			for {
				s.describeMu.Lock()
				draft := s.describeDrafts["query"]
				joined := draft != nil && len(draft.listeners) == 2
				s.describeMu.Unlock()
				if joined {
					break
				}
				if ctx.Err() != nil {
					t.Fatal("second subscriber did not join")
				}
				time.Sleep(time.Millisecond)
			}
			cancelFirst()
			if err := <-firstDone; !errors.Is(err, context.Canceled) || draftCtx.Err() != nil {
				t.Fatalf("initiator: %v, shared context: %v", err, draftCtx.Err())
			}
			if leaveLast {
				cancelSecond()
				if err := <-secondDone; !errors.Is(err, context.Canceled) || !errors.Is(draftCtx.Err(), context.Canceled) {
					t.Fatalf("last subscriber: %v, shared context: %v", err, draftCtx.Err())
				}
			} else {
				close(agent.release)
				if err := <-secondDone; err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

type retryDraftAgent struct {
	err error
}

func (a *retryDraftAgent) DescribeCollectionAvailable() bool { return true }

func (a *retryDraftAgent) DescribeCollection(context.Context, string) (*core.CollectionSpec, error) {
	if a.err != nil {
		err := a.err
		a.err = nil
		return nil, err
	}
	return &core.CollectionSpec{Name: "Recovered draft"}, nil
}

func TestDescriptiveDraftRetriesAfterTransientFailureExpires(t *testing.T) {
	now := time.Unix(100, 0)
	s := &Service{now: func() time.Time { return now }}
	transient := errors.New("temporary model failure")
	s.SetDescribeAgent(&retryDraftAgent{err: transient})
	request := func() (*core.CollectionSpec, error) {
		return s.describeSpec(context.Background(), "query", "Query", func(*core.CollectionSpec, []core.Title) {})
	}
	for range 2 {
		if _, err := request(); !errors.Is(err, transient) {
			t.Fatalf("expected cached transient failure, got %v", err)
		}
	}
	now = now.Add(time.Minute)
	if spec, err := request(); err != nil || spec == nil || spec.Name != "Recovered draft" {
		t.Fatalf("retry: %+v, %v", spec, err)
	}
}

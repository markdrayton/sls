package strava

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testClient(f roundTripFunc) *Client {
	hc := &http.Client{Transport: f}
	creds := &Credentials{accessToken: func() (string, error) { return "x", nil }}
	return &Client{creds, hc}
}

func respond(body string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestFetchErrorIsReturned(t *testing.T) {
	failure := errors.New("network down")
	c := testClient(func(*http.Request) (*http.Response, error) { return nil, failure })

	fetches := map[string]func() error{
		"incremental activities": func() error {
			_, err := c.Activities(1, time.Unix(1000, 0))
			return err
		},
		"full activities": func() error {
			_, err := c.Activities(1, time.Unix(0, 0))
			return err
		},
		"gears": func() error {
			_, err := c.Gears(make([]string, 3*numWorkers))
			return err
		},
	}
	for name, fetch := range fetches {
		done := make(chan error, 1)
		go func() { done <- fetch() }()
		select {
		case err := <-done:
			if !errors.Is(err, failure) {
				t.Errorf("%s: got error %v, want %v", name, err, failure)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: hung", name)
		}
	}
}

func TestGears(t *testing.T) {
	c := testClient(func(r *http.Request) (*http.Response, error) {
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		return respond(`{"id":"` + id + `","name":"bike"}`)
	})

	gears, err := c.Gears([]string{"b1", "b2"})
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]int)
	for _, g := range gears {
		got[g.Id]++
	}
	if len(gears) != 2 || got["b1"] != 1 || got["b2"] != 1 {
		t.Errorf("got %+v, want b1 and b2", gears)
	}
}

func TestActivitiesPaging(t *testing.T) {
	// Full fetches are batched; incremental fetches are serial
	for epoch, wantRequests := range map[int64]int{0: 2 * numWorkers, 1000: numWorkers + 3} {
		var requests atomic.Int64
		last := numWorkers + 3 // the short page, in the second batch
		c := testClient(func(r *http.Request) (*http.Response, error) {
			requests.Add(1)
			page, err := strconv.Atoi(r.URL.Query().Get("page"))
			if err != nil {
				return nil, err
			}
			n := 0
			if page < last {
				n = perPage
			} else if page == last {
				n = 1
			}
			return respond("[" + strings.TrimSuffix(strings.Repeat(fmt.Sprintf(`{"id":%d},`, page), n), ",") + "]")
		})

		activities, err := c.Activities(1, time.Unix(epoch, 0))
		if err != nil {
			t.Fatal(err)
		}
		if want := (last-1)*perPage + 1; len(activities) != want {
			t.Fatalf("epoch %d: got %d activities, want %d", epoch, len(activities), want)
		}
		for i, a := range activities {
			if want := int64(i/perPage + 1); a.Id != want {
				t.Fatalf("epoch %d: activity %d is from page %d, want %d", epoch, i, a.Id, want)
			}
		}
		if got := int(requests.Load()); got != wantRequests {
			t.Errorf("epoch %d: made %d requests, want %d", epoch, got, wantRequests)
		}
	}
}

func TestMissingTokenIsReturned(t *testing.T) {
	c := NewClient(1, "secret", filepath.Join(t.TempDir(), "token"))
	if _, err := c.Gears([]string{"b1"}); err == nil {
		t.Error("no error for a missing token file")
	}
}

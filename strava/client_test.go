package strava

import (
	"errors"
	"io/ioutil"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testClient(f roundTripFunc) *Client {
	hc := &http.Client{Transport: f}
	creds := &Credentials{mutex: &sync.Mutex{}, hc: hc, token: token{AccessToken: "x"}}
	return &Client{creds, hc}
}

func respond(body string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: ioutil.NopCloser(strings.NewReader(body))}, nil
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

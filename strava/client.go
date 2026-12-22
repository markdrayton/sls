package strava

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"
)

const urlActivities = "https://www.strava.com/api/v3/athletes/%d/activities?after=%d&page=%d&per_page=%d"
const urlGear = "https://www.strava.com/api/v3/gear/%s"

type Client struct {
	creds *Credentials
	hc    *http.Client
}

const (
	perPage    = 100
	numWorkers = 10
)

func NewClient(clientId int, clientSecret, tokenPath string) *Client {
	hc := &http.Client{}
	return &Client{
		NewCredentials(clientId, clientSecret, tokenPath, hc),
		hc,
	}
}

func (c *Client) Activities(athleteId int64, epoch time.Time) (Activities, error) {
	// A full fetch spans many pages so request them in parallel batches. A
	// non-zero epoch implies some cached data was found, leaving few pages to
	// fetch, so request those serially.
	batchSize := numWorkers
	if epoch.Unix() > 0 {
		batchSize = 1
	}

	activities := make(Activities, 0)
	for first := 1; ; first += batchSize {
		pages := make([]Activities, batchSize)
		group, ctx := errgroup.WithContext(context.Background())
		for i := range pages {
			u := fmt.Sprintf(urlActivities, athleteId, epoch.Unix(), first+i, perPage)
			group.Go(func() error {
				return c.get(ctx, u, &pages[i])
			})
		}
		if err := group.Wait(); err != nil {
			return nil, err
		}

		for _, page := range pages {
			activities = append(activities, page...)
			// A short page signifies the end of the activity set
			if len(page) < perPage {
				return activities, nil
			}
		}
	}
}

func (c *Client) Gears(gearIds []string) ([]Gear, error) {
	gears := make([]Gear, len(gearIds))
	group, ctx := errgroup.WithContext(context.Background())
	group.SetLimit(numWorkers)
	for i, gearId := range gearIds {
		group.Go(func() error {
			return c.get(ctx, fmt.Sprintf(urlGear, gearId), &gears[i])
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return gears, nil
}

// get fetches url and unmarshals the response into v
func (c *Client) get(ctx context.Context, url string, v any) error {
	slog.Debug("fetching " + url)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	token, err := c.creds.accessToken()
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return unmarshal(data, v)
}

func unmarshal(data []byte, v any) error {
	if isFault(data) {
		return fmt.Errorf("client API error: %s", string(data))
	}
	err := json.Unmarshal(data, v)
	if err != nil {
		return err
	}
	return nil
}

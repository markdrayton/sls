package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"

	"github.com/markdrayton/sls/geo"
	"github.com/markdrayton/sls/googlemaps"
	"github.com/markdrayton/sls/strava"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

type GearMap map[string]strava.Gear

type LocationMap map[geo.LatLng]googlemaps.GeocodeResult

type CompositeActivity struct {
	A  strava.Activity          `json:"activity"`
	G  strava.Gear              `json:"gear"`
	SL googlemaps.GeocodeResult `json:"start_location"`
}

type sls struct {
	athleteId     int64
	activityCache string
	gearCache     string
	locationCache string
	refreshCache  bool
	// look up every location again rather than only new ones
	refreshLocations bool
	sc               *strava.Client
	gc               *googlemaps.Client
}

func (s *sls) activities() (strava.Activities, error) {
	var cached strava.Activities
	if !s.refreshCache {
		var err error
		cached, err = s.readActivityCache()
		if err != nil {
			return nil, err
		}
	}

	epoch := time.Unix(0, 0)
	if len(cached) > 0 {
		epoch = cached[len(cached)-1].StartDate
	}

	new, err := s.sc.Activities(s.athleteId, epoch)
	if err != nil {
		return nil, err
	}

	all := append(cached, new...)
	sort.Sort(all)
	return all, nil
}

// Return a list of unique gear IDs
func gearIds(activities strava.Activities) []string {
	gearIDMap := make(map[string]struct{})
	for _, a := range activities {
		if a.GearId != "" {
			gearIDMap[a.GearId] = struct{}{}
		}
	}

	gearIds := make([]string, 0, len(gearIDMap))
	for id := range gearIDMap {
		gearIds = append(gearIds, id)
	}
	return gearIds
}

func (s *sls) gears(activities strava.Activities) (GearMap, error) {
	gm := make(GearMap)
	if !s.refreshCache {
		var err error
		gm, err = s.readGearCache()
		if err != nil {
			return nil, err
		}
	}

	missing := make([]string, 0)
	for _, gearId := range gearIds(activities) {
		_, ok := gm[gearId]
		if !ok {
			missing = append(missing, gearId)
		}
	}

	gears, err := s.sc.Gears(missing)
	if err != nil {
		return gm, err
	}

	for _, gear := range gears {
		gm[gear.Id] = gear
	}

	return gm, nil
}

// hasPlace reports whether an activity started somewhere worth naming
func hasPlace(a strava.Activity) bool {
	return !a.StartLatLng.IsZero() && !strings.HasPrefix(a.Type, "Virtual")
}

func roundedStartLocations(activities strava.Activities) []geo.LatLng {
	rounded := make(map[geo.LatLng]struct{})
	for _, a := range activities {
		if hasPlace(a) {
			rounded[geo.RoundLatLng(a.StartLatLng)] = struct{}{}
		}
	}

	points := make([]geo.LatLng, 0)
	for latLng := range rounded {
		points = append(points, latLng)
	}
	return points
}

func (s *sls) startLocations(activities strava.Activities) (LocationMap, error) {
	if s.refreshLocations && s.gc.APIKey == "" {
		return nil, errors.New("can't refresh locations without google_maps_api_key")
	}

	// Read even when refreshing the activity cache, as places rarely change
	cached, err := s.readLocationCache()
	if err != nil {
		return nil, err
	}

	// Only locations still in use are carried over to the new cache
	lm := make(LocationMap)

	missing := make([]geo.LatLng, 0)
	// group start locations into 2km cells to reduce the number of API calls
	for _, point := range roundedStartLocations(activities) {
		location, ok := cached[point]
		if ok {
			lm[point] = location
		}
		if !ok || s.refreshLocations {
			missing = append(missing, point)
		}
	}

	locations, err := s.gc.GeocodePoints(missing)
	// Keep successful lookups even if others failed
	for _, location := range locations {
		lm[location.LatLng] = location
	}

	return lm, err
}

func (s *sls) readActivityCache() (strava.Activities, error) {
	var activities strava.Activities
	err := readCache(s.activityCache, &activities)
	return activities, err
}

func (s *sls) writeActivityCache(activities strava.Activities) error {
	return writeCache(s.activityCache, activities)
}

func (s *sls) readGearCache() (GearMap, error) {
	gm := make(GearMap)
	err := readCache(s.gearCache, &gm)
	return gm, err
}

func (s *sls) writeGearCache(gm GearMap) error {
	return writeCache(s.gearCache, gm)
}

func (s *sls) readLocationCache() (LocationMap, error) {
	var locations []googlemaps.GeocodeResult
	err := readCache(s.locationCache, &locations)

	lm := make(LocationMap)
	for _, location := range locations {
		lm[location.LatLng] = location
	}
	return lm, err
}

func (s *sls) writeLocationCache(lm LocationMap) error {
	var locations []googlemaps.GeocodeResult
	for _, location := range lm {
		locations = append(locations, location)
	}
	return writeCache(s.locationCache, locations)
}

func loadConfig() {
	pflag.BoolP("all", "a", false, "show all columns")
	pflag.BoolP("power", "p", false, "show power-related columns")
	pflag.BoolP("start", "s", false, "show start location")
	pflag.BoolP("time", "t", false, "show activity duration")
	pflag.BoolP("json", "j", false, "JSON output")
	pflag.BoolP("refresh", "r", false, "fully refresh cache")
	pflag.Bool("refresh-locations", false, "look up all start locations again")
	pflag.BoolP("debug", "d", false, "debug logging")
	pflag.CommandLine.SortFlags = false
	pflag.Parse()

	homeDir, err := os.UserHomeDir()
	if err != nil {
		log.Fatalf("Failed to determine home directory")
	}
	slsDir := path.Join(homeDir, ".sls")
	viper.SetConfigFile(path.Join(slsDir, "config.toml"))
	viper.SetDefault("activity_cache", path.Join(slsDir, "activities.json"))
	viper.SetDefault("gear_cache", path.Join(slsDir, "gear.json"))
	viper.SetDefault("location_cache", path.Join(slsDir, "locations.json"))
	viper.SetDefault("token_path", path.Join(slsDir, "token"))

	err = viper.ReadInConfig()
	if err != nil {
		log.Fatalf("Couldn't read config: %s", err)
	}

	viper.BindPFlags(pflag.CommandLine)

	if viper.GetBool("debug") {
		log.SetLevel(log.DebugLevel)
	}
}

func main() {
	loadConfig()

	s := sls{
		athleteId:        viper.GetInt64("athlete_id"),
		activityCache:    viper.GetString("activity_cache"),
		gearCache:        viper.GetString("gear_cache"),
		locationCache:    viper.GetString("location_cache"),
		refreshCache:     viper.GetBool("refresh"),
		refreshLocations: viper.GetBool("refresh-locations"),
		sc: strava.NewClient(
			viper.GetInt("client_id"),
			viper.GetString("client_secret"),
			viper.GetString("token_path"),
		),
		gc: googlemaps.NewClient(
			viper.GetString("google_maps_api_key"),
		),
	}

	activities, err := s.activities()
	if err != nil {
		log.Fatalf("fatal error: %s", err)
	}

	gears, err := s.gears(activities)
	if err != nil {
		log.Fatalf("fatal error: %s", err)
	}

	// Save these before geocoding so that a failed lookup doesn't lose them
	err = s.writeActivityCache(activities)
	if err != nil {
		log.Fatalf("fatal error: %s", err)
	}
	err = s.writeGearCache(gears)
	if err != nil {
		log.Fatalf("fatal error: %s", err)
	}

	opts := columnOpts{
		power: viper.GetBool("power"),
		start: viper.GetBool("start"),
		time:  viper.GetBool("time"),
		all:   viper.GetBool("all"),
	}

	var locations LocationMap
	// Geocoding costs money so only do it if locations will be used
	if opts.start || opts.all || viper.GetBool("json") || s.refreshLocations {
		locations, err = s.startLocations(activities)
		var writeErr error
		if locations != nil {
			writeErr = s.writeLocationCache(locations)
		}
		if err != nil {
			log.Fatalf("fatal error: %s", err)
		}
		if writeErr != nil {
			log.Fatalf("fatal error: %s", writeErr)
		}
	}

	compositeActivities := make([]CompositeActivity, 0, len(activities))
	for _, a := range activities {
		var gear strava.Gear
		if _, ok := gears[a.GearId]; ok {
			gear = gears[a.GearId]
		}
		var location googlemaps.GeocodeResult
		if l, ok := locations[geo.RoundLatLng(a.StartLatLng)]; ok && hasPlace(a) {
			location = l
		}
		compositeActivities = append(compositeActivities, CompositeActivity{a, gear, location})
	}

	if viper.GetBool("json") {
		j, err := json.Marshal(compositeActivities)
		if err != nil {
			log.Fatalf("Coudln't marshal to JSON: %s", err)
		}
		fmt.Print(string(j))
	} else {
		formatter := NewActivityFormatter(opts)
		for _, line := range formatter.Format(compositeActivities) {
			fmt.Println(line)
		}
	}
}

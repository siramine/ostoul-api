package v1_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/school"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func seedSchoolRouteWithStops() *memSchool {
	m := newMemSchool()
	lat1, lng1 := 33.57, -7.59
	lat2, lng2 := 33.58, -7.58
	lat3, lng3 := 33.59, -7.57
	m.routes["org_a"] = map[string]school.Route{
		"srt_1": {ID: "srt_1", TenantID: "org_a", Name: "Morning", Direction: "outbound", Active: true},
	}
	m.stops["org_a"] = map[string]school.Stop{
		"ssp_1": {ID: "ssp_1", TenantID: "org_a", RouteID: "srt_1", Seq: 1, Name: "A", Lat: &lat1, Lng: &lng1},
		"ssp_2": {ID: "ssp_2", TenantID: "org_a", RouteID: "srt_1", Seq: 2, Name: "B", Lat: &lat2, Lng: &lng2},
		"ssp_3": {ID: "ssp_3", TenantID: "org_a", RouteID: "srt_1", Seq: 3, Name: "C", Lat: &lat3, Lng: &lng3},
	}
	return m
}

type schoolRouteGeometryOut struct {
	DistanceM float64     `json:"distanceM"`
	DurationS float64     `json:"durationS"`
	Geometry  [][]float64 `json:"geometry"`
	Source    string      `json:"source"`
	Legs      []struct {
		DistanceM float64 `json:"distanceM"`
		DurationS float64 `json:"durationS"`
	} `json:"legs"`
}

func schoolRouteTestHandler(t *testing.T, router routing.Client) (*v1.Handler, string) {
	t.Helper()
	jwt := auth.NewJWTManager("school-route-test-secret", time.Hour)
	tok, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := v1.NewHandler(v1.Dependencies{
		Env: "test",
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_a": {"org_a": "Admin"},
		}},
		Billing: planBilling{planByTenant: map[string]string{"org_a": "professional"}},
		School:  seedSchoolRouteWithStops(),
		Routing: router,
		JobRouteCacheTTL: time.Minute,
	})
	return h, tok.AccessToken
}

func TestGetSchoolRouteGeometry_OSRM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/route/v1/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"routes":[{
				"distance":4500,
				"duration":600,
				"geometry":{"coordinates":[[-7.59,33.57],[-7.585,33.575],[-7.57,33.59]]},
				"legs":[{"distance":2200,"duration":300},{"distance":2300,"duration":300}]
			}]
		}`))
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	h, token := schoolRouteTestHandler(t, router)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/school/routes/srt_1/route", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out schoolRouteGeometryOut
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "osrm" || len(out.Geometry) != 3 {
		t.Fatalf("got %+v", out)
	}
	if out.DistanceM != 4500 || out.DurationS != 600 {
		t.Fatalf("aggregates %+v", out)
	}
	if len(out.Legs) != 2 {
		t.Fatalf("legs %+v", out.Legs)
	}
}

func TestGetSchoolRouteGeometry_OSRMDownEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	h, token := schoolRouteTestHandler(t, router)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/school/routes/srt_1/route", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out schoolRouteGeometryOut
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "" || len(out.Geometry) != 0 {
		t.Fatalf("expected empty geometry, got %+v", out)
	}
}

func TestGetSchoolRouteGeometry_RoutingDisabled(t *testing.T) {
	h, token := schoolRouteTestHandler(t, nil)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/school/routes/srt_1/route", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var out schoolRouteGeometryOut
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Geometry) != 0 {
		t.Fatalf("want empty, got %+v", out)
	}
}

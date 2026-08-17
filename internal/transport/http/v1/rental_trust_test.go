package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/immobilize"
	"github.com/ostoul/ostoul-api/internal/rental"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type memRental struct {
	mu           sync.Mutex
	customers    map[string]map[string]rental.Customer
	ratePlans    map[string]map[string]rental.RatePlan
	agreements   map[string]map[string]rental.Agreement
	reviews      map[string]map[string]rental.RenterReview
	reviewsByAgr map[string]map[string]string
	flags        map[string]map[string]rental.ReviewFlag
}

func newMemRental() *memRental {
	return &memRental{
		customers:  map[string]map[string]rental.Customer{},
		ratePlans:  map[string]map[string]rental.RatePlan{},
		agreements: map[string]map[string]rental.Agreement{},
	}
}

func (m *memRental) ensure(tid string) {
	if m.customers[tid] == nil {
		m.customers[tid] = map[string]rental.Customer{}
	}
	if m.ratePlans[tid] == nil {
		m.ratePlans[tid] = map[string]rental.RatePlan{}
	}
	if m.agreements[tid] == nil {
		m.agreements[tid] = map[string]rental.Agreement{}
	}
}

func (m *memRental) CreateCustomer(_ context.Context, tenantID string, in rental.CreateCustomerInput) (rental.Customer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	c := rental.Customer{
		ID: ids.New("rcu"), TenantID: tenantID, Name: strings.TrimSpace(in.Name),
		Email: in.Email, Phone: in.Phone, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.customers[tenantID][c.ID] = c
	return c, nil
}

func (m *memRental) GetCustomer(_ context.Context, tenantID, id string) (rental.Customer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	c, ok := m.customers[tenantID][id]
	if !ok {
		return rental.Customer{}, apperr.NotFound("rental customer")
	}
	return c, nil
}

func (m *memRental) ListCustomers(_ context.Context, tenantID string, _ rental.CustomerListFilter) ([]rental.Customer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]rental.Customer, 0, len(m.customers[tenantID]))
	for _, c := range m.customers[tenantID] {
		out = append(out, c)
	}
	return out, nil
}

func (m *memRental) PatchCustomer(ctx context.Context, tenantID, id string, _ rental.PatchCustomerInput) (rental.Customer, error) {
	return m.GetCustomer(ctx, tenantID, id)
}

func (m *memRental) CreateRatePlan(_ context.Context, tenantID string, in rental.CreateRatePlanInput) (rental.RatePlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	p := rental.RatePlan{
		ID: ids.New("rrp"), TenantID: tenantID, Name: strings.TrimSpace(in.Name),
		Currency: "MAD", Active: true, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.ratePlans[tenantID][p.ID] = p
	return p, nil
}

func (m *memRental) GetRatePlan(_ context.Context, tenantID, id string) (rental.RatePlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	p, ok := m.ratePlans[tenantID][id]
	if !ok {
		return rental.RatePlan{}, apperr.NotFound("rental rate plan")
	}
	return p, nil
}

func (m *memRental) ListRatePlans(_ context.Context, tenantID string, _ rental.RatePlanListFilter) ([]rental.RatePlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]rental.RatePlan, 0, len(m.ratePlans[tenantID]))
	for _, p := range m.ratePlans[tenantID] {
		out = append(out, p)
	}
	return out, nil
}

func (m *memRental) PatchRatePlan(ctx context.Context, tenantID, id string, _ rental.PatchRatePlanInput) (rental.RatePlan, error) {
	return m.GetRatePlan(ctx, tenantID, id)
}

func (m *memRental) CreateAgreement(_ context.Context, tenantID string, in rental.CreateAgreementInput) (rental.Agreement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.customers[tenantID][in.CustomerID]; !ok {
		return rental.Agreement{}, apperr.NotFound("rental customer")
	}
	a := rental.Agreement{
		ID: ids.New("rag"), TenantID: tenantID, CustomerID: in.CustomerID,
		VehicleID: in.VehicleID, RatePlanID: in.RatePlanID, Status: rental.StatusDraft,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.agreements[tenantID][a.ID] = a
	return a, nil
}

func (m *memRental) GetAgreement(_ context.Context, tenantID, id string) (rental.Agreement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	a, ok := m.agreements[tenantID][id]
	if !ok {
		return rental.Agreement{}, apperr.NotFound("rental agreement")
	}
	return a, nil
}

func (m *memRental) ListAgreements(_ context.Context, tenantID string, _ rental.AgreementListFilter) ([]rental.Agreement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]rental.Agreement, 0, len(m.agreements[tenantID]))
	for _, a := range m.agreements[tenantID] {
		out = append(out, a)
	}
	return out, nil
}

func (m *memRental) PatchAgreement(ctx context.Context, tenantID, id string, _ rental.PatchAgreementInput) (rental.Agreement, error) {
	return m.GetAgreement(ctx, tenantID, id)
}
func (m *memRental) ReserveAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	return m.GetAgreement(ctx, tenantID, id)
}
func (m *memRental) ActivateAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	return m.GetAgreement(ctx, tenantID, id)
}
func (m *memRental) CancelAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	return m.GetAgreement(ctx, tenantID, id)
}
func (m *memRental) CloseAgreement(ctx context.Context, tenantID, id string) (rental.Agreement, error) {
	return m.GetAgreement(ctx, tenantID, id)
}

func (m *memRental) ListAvailability(context.Context, string, rental.AvailabilityFilter) ([]rental.VehicleBlock, error) {
	return nil, nil
}
func (m *memRental) CreateBlock(context.Context, string, rental.CreateBlockInput) (rental.VehicleBlock, error) {
	return rental.VehicleBlock{}, apperr.Unavailable("not implemented")
}
func (m *memRental) GetBlock(context.Context, string, string) (rental.VehicleBlock, error) {
	return rental.VehicleBlock{}, apperr.NotFound("rental_vehicle_block")
}
func (m *memRental) PatchBlock(context.Context, string, string, rental.PatchBlockInput) (rental.VehicleBlock, error) {
	return rental.VehicleBlock{}, apperr.NotFound("rental_vehicle_block")
}
func (m *memRental) DeleteBlock(context.Context, string, string) error {
	return apperr.NotFound("rental_vehicle_block")
}
func (m *memRental) CheckoutAgreement(context.Context, string, string, string, rental.CheckoutInput) (rental.Checkout, error) {
	return rental.Checkout{}, apperr.Unavailable("not implemented")
}
func (m *memRental) GetCheckout(context.Context, string, string) (rental.Checkout, error) {
	return rental.Checkout{}, apperr.NotFound("checkout")
}
func (m *memRental) ReturnAgreement(context.Context, string, string, string, rental.ReturnInput) (rental.Return, error) {
	return rental.Return{}, apperr.Unavailable("not implemented")
}
func (m *memRental) GetReturn(context.Context, string, string) (rental.Return, error) {
	return rental.Return{}, apperr.NotFound("return")
}
func (m *memRental) AppendReturnPhoto(context.Context, string, string, string) (rental.Return, error) {
	return rental.Return{}, apperr.NotFound("return")
}
func (m *memRental) ExtendAgreement(context.Context, string, string, rental.ExtendInput) (rental.Agreement, error) {
	return rental.Agreement{}, apperr.Unavailable("not implemented")
}
func (m *memRental) CreateDamageReport(context.Context, string, string, string, rental.CreateDamageInput) (rental.DamageReport, error) {
	return rental.DamageReport{}, apperr.Unavailable("not implemented")
}
func (m *memRental) ListDamageReports(context.Context, string, string) ([]rental.DamageReport, error) {
	return nil, nil
}
func (m *memRental) SetAgreementLimits(context.Context, string, string, rental.SetLimitsInput) (rental.Agreement, error) {
	return rental.Agreement{}, apperr.Unavailable("not implemented")
}
func (m *memRental) ListAgreementGeofences(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (m *memRental) ListBreaches(context.Context, string, string) ([]rental.LimitBreach, error) {
	return nil, nil
}
func (m *memRental) ListOverdueAgreements(context.Context, string, int) ([]rental.OverdueAgreement, error) {
	return nil, nil
}
func (m *memRental) ListCharges(context.Context, string, string) ([]rental.UsageCharge, error) {
	return nil, nil
}
func (m *memRental) RecomputeCharges(context.Context, string, string) ([]rental.UsageCharge, error) {
	return nil, nil
}
func (m *memRental) ListUtilization(context.Context, string, rental.UtilizationFilter) ([]rental.UtilizationRow, error) {
	return nil, nil
}
func (m *memRental) DeclareStolen(context.Context, string, string, string, rental.DeclareStolenInput) (rental.StolenCase, error) {
	return rental.StolenCase{}, apperr.Unavailable("not implemented")
}
func (m *memRental) ResolveStolen(context.Context, string, string, string, rental.ResolveStolenInput) (rental.StolenCase, error) {
	return rental.StolenCase{}, apperr.Unavailable("not implemented")
}
func (m *memRental) GetStolenCase(context.Context, string, string) (rental.StolenCase, error) {
	return rental.StolenCase{}, apperr.NotFound("stolen case")
}
func (m *memRental) ListStolenCases(context.Context, string, rental.StolenListFilter) ([]rental.StolenCase, error) {
	return nil, nil
}
func (m *memRental) LinkStolenImmobilizeRequest(context.Context, string, string, string) (rental.StolenCase, error) {
	return rental.StolenCase{}, apperr.Unavailable("not implemented")
}
func (m *memRental) FindAttributionByVehicle(context.Context, string, string, time.Time) (rental.Attribution, bool, error) {
	return rental.Attribution{}, false, nil
}
func (m *memRental) FindAttributionByVehicles(context.Context, string, []rental.AttributionKey) (map[string]rental.Attribution, error) {
	return map[string]rental.Attribution{}, nil
}

func (m *memRental) ensureReviews() {
	if m.reviews == nil {
		m.reviews = map[string]map[string]rental.RenterReview{}
	}
	if m.reviewsByAgr == nil {
		m.reviewsByAgr = map[string]map[string]string{}
	}
	if m.flags == nil {
		m.flags = map[string]map[string]rental.ReviewFlag{}
	}
}

func (m *memRental) CreateRenterReview(_ context.Context, tenantID, agreementID, actorID string, in rental.CreateRenterReviewInput) (rental.RenterReview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	m.ensureReviews()
	if !rental.ValidRating(in.Punctuality) || !rental.ValidRating(in.Cleanliness) ||
		!rental.ValidRating(in.Communication) || !rental.ValidRating(in.VehicleRespect) {
		return rental.RenterReview{}, apperr.Validation("rating must be 1–5")
	}
	a, ok := m.agreements[tenantID][agreementID]
	if !ok {
		return rental.RenterReview{}, apperr.NotFound("rental agreement")
	}
	if !rental.IsCompletedStatus(a.Status) {
		return rental.RenterReview{}, apperr.Conflict("review allowed only after return or close")
	}
	if m.reviewsByAgr[tenantID] == nil {
		m.reviewsByAgr[tenantID] = map[string]string{}
	}
	if _, exists := m.reviewsByAgr[tenantID][agreementID]; exists {
		return rental.RenterReview{}, apperr.Conflict("review already exists")
	}
	rev := rental.RenterReview{
		ID: ids.New("rrv"), TenantID: tenantID, AgreementID: agreementID,
		CustomerID: a.CustomerID, VehicleID: a.VehicleID,
		Punctuality: in.Punctuality, Cleanliness: in.Cleanliness,
		Communication: in.Communication, VehicleRespect: in.VehicleRespect,
		Comment:      strings.TrimSpace(in.Comment),
		OverallScore: rental.OverallScore(in.Punctuality, in.Cleanliness, in.Communication, in.VehicleRespect),
		CreatedBy:    actorID, Visibility: rental.ReviewVisible, CreatedAt: time.Now().UTC(),
	}
	if m.reviews[tenantID] == nil {
		m.reviews[tenantID] = map[string]rental.RenterReview{}
	}
	m.reviews[tenantID][rev.ID] = rev
	m.reviewsByAgr[tenantID][agreementID] = rev.ID
	m.recomputeCustomerLocked(tenantID, a.CustomerID)
	return rev, nil
}

func (m *memRental) GetRenterReview(_ context.Context, tenantID, agreementID string) (rental.RenterReview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureReviews()
	id, ok := m.reviewsByAgr[tenantID][agreementID]
	if !ok {
		return rental.RenterReview{}, apperr.NotFound("rental_renter_review")
	}
	return m.reviews[tenantID][id], nil
}

func (m *memRental) GetCustomerHistory(ctx context.Context, tenantID, customerID string, includeHidden bool) (rental.CustomerHistory, error) {
	c, err := m.GetCustomer(ctx, tenantID, customerID)
	if err != nil {
		return rental.CustomerHistory{}, err
	}
	reviews, err := m.ListCustomerReviews(ctx, tenantID, customerID, includeHidden, 50)
	if err != nil {
		return rental.CustomerHistory{}, err
	}
	return rental.CustomerHistory{Customer: c, Stats: rental.StatsFromCustomer(c), RecentReviews: reviews}, nil
}

func (m *memRental) ListCustomerReviews(_ context.Context, tenantID, customerID string, includeHidden bool, _ int) ([]rental.RenterReview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureReviews()
	out := make([]rental.RenterReview, 0)
	for _, rev := range m.reviews[tenantID] {
		if rev.CustomerID != customerID {
			continue
		}
		if !includeHidden && rev.Visibility == rental.ReviewHidden {
			continue
		}
		out = append(out, rev)
	}
	return out, nil
}

func (m *memRental) FlagRenterReview(_ context.Context, tenantID, reviewID, actorID string, in rental.FlagRenterReviewInput) (rental.ReviewFlag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureReviews()
	if strings.TrimSpace(in.Reason) == "" {
		return rental.ReviewFlag{}, apperr.Validation("reason required")
	}
	if _, ok := m.reviews[tenantID][reviewID]; !ok {
		return rental.ReviewFlag{}, apperr.NotFound("rental_renter_review")
	}
	if m.flags[tenantID] == nil {
		m.flags[tenantID] = map[string]rental.ReviewFlag{}
	}
	f := rental.ReviewFlag{
		ID: ids.New("rrf"), TenantID: tenantID, ReviewID: reviewID,
		Reason: strings.TrimSpace(in.Reason), Notes: strings.TrimSpace(in.Notes),
		Status: rental.FlagOpen, CreatedBy: actorID, CreatedAt: time.Now().UTC(),
	}
	m.flags[tenantID][f.ID] = f
	return f, nil
}

func (m *memRental) ListReviewFlags(_ context.Context, tenantID string, f rental.ReviewFlagListFilter) ([]rental.ReviewFlag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureReviews()
	out := make([]rental.ReviewFlag, 0)
	for _, item := range m.flags[tenantID] {
		if f.Status != "" && item.Status != f.Status {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (m *memRental) ResolveReviewFlag(_ context.Context, tenantID, flagID, actorID string, in rental.ResolveReviewFlagInput) (rental.ReviewFlag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureReviews()
	item, ok := m.flags[tenantID][flagID]
	if !ok {
		return rental.ReviewFlag{}, apperr.NotFound("rental_renter_review_flag")
	}
	st := strings.TrimSpace(in.Status)
	if st == "" {
		st = rental.FlagResolved
	}
	item.Status = st
	item.ResolvedBy = actorID
	now := time.Now().UTC()
	item.ResolvedAt = &now
	m.flags[tenantID][flagID] = item
	return item, nil
}

func (m *memRental) SetReviewVisibility(_ context.Context, tenantID, reviewID, _ string, visibility string) (rental.RenterReview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureReviews()
	rev, ok := m.reviews[tenantID][reviewID]
	if !ok {
		return rental.RenterReview{}, apperr.NotFound("rental_renter_review")
	}
	if visibility != rental.ReviewVisible && visibility != rental.ReviewHidden {
		return rental.RenterReview{}, apperr.Validation("visibility must be visible or hidden")
	}
	rev.Visibility = visibility
	m.reviews[tenantID][reviewID] = rev
	m.recomputeCustomerLocked(tenantID, rev.CustomerID)
	return rev, nil
}

func (m *memRental) recomputeCustomerLocked(tenantID, customerID string) {
	c, ok := m.customers[tenantID][customerID]
	if !ok {
		return
	}
	var n, sumP, sumC, sumCo, sumV int
	var sumO float64
	for _, rev := range m.reviews[tenantID] {
		if rev.CustomerID != customerID || rev.Visibility != rental.ReviewVisible {
			continue
		}
		n++
		sumP += rev.Punctuality
		sumC += rev.Cleanliness
		sumCo += rev.Communication
		sumV += rev.VehicleRespect
		sumO += rev.OverallScore
	}
	c.ReviewCount = n
	if n == 0 {
		c.AvgPunctuality, c.AvgCleanliness, c.AvgCommunication, c.AvgVehicleRespect, c.AvgOverall = nil, nil, nil, nil, nil
	} else {
		p := float64(sumP) / float64(n)
		cl := float64(sumC) / float64(n)
		co := float64(sumCo) / float64(n)
		v := float64(sumV) / float64(n)
		o := sumO / float64(n)
		c.AvgPunctuality, c.AvgCleanliness, c.AvgCommunication, c.AvgVehicleRespect, c.AvgOverall = &p, &cl, &co, &v, &o
	}
	m.customers[tenantID][customerID] = c
}

var _ rental.Service = (*memRental)(nil)

type memImmobilize struct {
	mu       sync.Mutex
	requests map[string]map[string]immobilize.Request
}

func newMemImmobilize() *memImmobilize {
	return &memImmobilize{requests: map[string]map[string]immobilize.Request{}}
}

func (m *memImmobilize) ensure(tid string) {
	if m.requests[tid] == nil {
		m.requests[tid] = map[string]immobilize.Request{}
	}
}

func (m *memImmobilize) CreateRequest(context.Context, string, string, immobilize.CreateRequestInput) (immobilize.Request, error) {
	return immobilize.Request{}, apperr.Unavailable("not implemented")
}

func (m *memImmobilize) GetRequest(_ context.Context, tenantID, id string) (immobilize.Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	req, ok := m.requests[tenantID][id]
	if !ok {
		return immobilize.Request{}, apperr.NotFound("immobilize request")
	}
	return req, nil
}

func (m *memImmobilize) ListRequests(_ context.Context, tenantID string, _ immobilize.ListFilter) ([]immobilize.Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]immobilize.Request, 0, len(m.requests[tenantID]))
	for _, r := range m.requests[tenantID] {
		out = append(out, r)
	}
	return out, nil
}

func (m *memImmobilize) Approve(context.Context, string, string, string) (immobilize.Request, error) {
	return immobilize.Request{}, apperr.Unavailable("not implemented")
}
func (m *memImmobilize) Reject(context.Context, string, string, string, immobilize.RejectInput) (immobilize.Request, error) {
	return immobilize.Request{}, apperr.Unavailable("not implemented")
}
func (m *memImmobilize) Restore(context.Context, string, string, string) (immobilize.Request, error) {
	return immobilize.Request{}, apperr.Unavailable("not implemented")
}
func (m *memImmobilize) GetPolicy(context.Context, string) (immobilize.TenantPolicy, error) {
	return immobilize.TenantPolicy{}, nil
}
func (m *memImmobilize) PatchPolicy(context.Context, string, *bool, *bool) (immobilize.TenantPolicy, error) {
	return immobilize.TenantPolicy{}, nil
}

func TestRentalTrustGates(t *testing.T) {
	jwt := auth.NewJWTManager("rental-trust-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokViewer, err := jwt.Sign(auth.Principal{
		UserID: "user_v", TenantID: "org_a", Email: "v@example.com", Roles: []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
		"user_v": {"org_a": "Viewer"},
		"user_s": {"org_starter": "Admin"},
	}}
	svc := newMemRental()
	svc.ensure("org_b")
	svc.customers["org_b"]["rcu_secret"] = rental.Customer{ID: "rcu_secret", TenantID: "org_b", Name: "Secret"}

	immo := newMemImmobilize()
	immo.ensure("org_b")
	immo.requests["org_b"]["imr_secret"] = immobilize.Request{ID: "imr_secret", TenantID: "org_b", Status: immobilize.StatusPendingApproval}

	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_a": "professional", "org_b": "enterprise", "org_starter": "starter",
		}},
		Rental:     svc,
		Immobilize: immo,
	})

	t.Run("starter rental forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/rental/customers", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("create customer rate plan agreement", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/customers", strings.NewReader(`{"name":"Alice"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create customer: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		var cust rental.Customer
		if err := json.Unmarshal(rec.Body.Bytes(), &cust); err != nil {
			t.Fatal(err)
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/rental/rate-plans", strings.NewReader(`{"name":"Daily"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create rate plan: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		var plan rental.RatePlan
		if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
			t.Fatal(err)
		}

		body := `{"customerId":"` + cust.ID + `","vehicleId":"veh_1","ratePlanId":"` + plan.ID + `"}`
		req = httptest.NewRequest(http.MethodPost, "/api/v1/rental/agreements", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create agreement: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/rental/customers/"+cust.ID, nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("get customer: expected 200, got %d", rec.Code)
		}
	})

	t.Run("foreign customer 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/rental/customers/rcu_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("viewer cannot mutate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/customers", strings.NewReader(`{"name":"Bob"}`))
		req.Header.Set("Authorization", "Bearer "+tokViewer.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("starter immobilize forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/immobilize/requests", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("foreign immobilize request 404", func(t *testing.T) {
		tokEnt, err := jwt.Sign(auth.Principal{
			UserID: "user_e", TenantID: "org_ent", Email: "e@example.com", Roles: []string{"Admin"},
		})
		if err != nil {
			t.Fatal(err)
		}
		membership.roles["user_e"] = map[string]string{"org_ent": "Admin"}
		hEnt := v1.NewHandler(v1.Dependencies{
			Auth:       jwt,
			Membership: membership,
			Billing:    planBilling{planByTenant: map[string]string{"org_ent": "enterprise", "org_b": "enterprise"}},
			Immobilize: immo,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/immobilize/requests/imr_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokEnt.AccessToken)
		rec := httptest.NewRecorder()
		hEnt.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d body %s", rec.Code, rec.Body.String())
		}
	})
}

func TestRenterReviewTrustGates(t *testing.T) {
	jwt := auth.NewJWTManager("rental-review-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokViewer, err := jwt.Sign(auth.Principal{
		UserID: "user_v", TenantID: "org_a", Email: "v@example.com", Roles: []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokWriter, err := jwt.Sign(auth.Principal{
		UserID: "user_d", TenantID: "org_a", Email: "d@example.com", Roles: []string{"Dispatcher"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
		"user_v": {"org_a": "Viewer"},
		"user_d": {"org_a": "Dispatcher"},
	}}
	svc := newMemRental()
	svc.ensure("org_a")
	svc.customers["org_a"]["rcu_1"] = rental.Customer{ID: "rcu_1", TenantID: "org_a", Name: "Alice"}
	svc.agreements["org_a"]["rag_draft"] = rental.Agreement{
		ID: "rag_draft", TenantID: "org_a", CustomerID: "rcu_1", Status: rental.StatusDraft,
	}
	svc.agreements["org_a"]["rag_done"] = rental.Agreement{
		ID: "rag_done", TenantID: "org_a", CustomerID: "rcu_1", VehicleID: "veh_1", Status: rental.StatusReturned,
	}
	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt, Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{"org_a": "professional"}},
		Rental:  svc,
	})
	body := `{"punctuality":5,"cleanliness":4,"communication":5,"vehicleRespect":3,"comment":"ok"}`

	t.Run("draft agreement conflict", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/agreements/rag_draft/renter-review", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("viewer cannot create", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/agreements/rag_done/renter-review", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokViewer.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	var created rental.RenterReview
	t.Run("create once", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/agreements/rag_done/renter-review", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created.OverallScore != 4.25 {
			t.Fatalf("overallScore: got %v want 4.25", created.OverallScore)
		}
	})

	t.Run("duplicate conflict", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/agreements/rag_done/renter-review", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("history visible", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/rental/customers/rcu_1/history", nil)
		req.Header.Set("Authorization", "Bearer "+tokViewer.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		var hist rental.CustomerHistory
		if err := json.Unmarshal(rec.Body.Bytes(), &hist); err != nil {
			t.Fatal(err)
		}
		if hist.Stats.ReviewCount != 1 {
			t.Fatalf("reviewCount: got %d want 1", hist.Stats.ReviewCount)
		}
	})

	t.Run("dispatcher can flag, not hide", func(t *testing.T) {
		flagBody := `{"reason":"inaccurate"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/renter-reviews/"+created.ID+"/flags", strings.NewReader(flagBody))
		req.Header.Set("Authorization", "Bearer "+tokWriter.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("flag: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		req = httptest.NewRequest(http.MethodPost, "/api/v1/rental/renter-reviews/"+created.ID+"/visibility", strings.NewReader(`{"visibility":"hidden"}`))
		req.Header.Set("Authorization", "Bearer "+tokWriter.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("hide: expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("admin hide", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rental/renter-reviews/"+created.ID+"/visibility", strings.NewReader(`{"visibility":"hidden"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		req = httptest.NewRequest(http.MethodGet, "/api/v1/rental/agreements/rag_done/renter-review", nil)
		req.Header.Set("Authorization", "Bearer "+tokViewer.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("hidden from viewer: expected 404, got %d", rec.Code)
		}
		req = httptest.NewRequest(http.MethodGet, "/api/v1/rental/agreements/rag_done/renter-review", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("admin can read hidden: expected 200, got %d", rec.Code)
		}
	})
}

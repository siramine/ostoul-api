package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type isolatingFuelAnalytics struct {
	byTenant     map[string]map[string]fuelanalytics.SupplierMapping
	imports      map[string]map[string]fuelanalytics.Import
	transactions map[string][]fuelanalytics.Transaction
}

func (s *isolatingFuelAnalytics) ensure(tenantID string) {
	if s.byTenant[tenantID] == nil {
		s.byTenant[tenantID] = map[string]fuelanalytics.SupplierMapping{}
	}
	if s.imports[tenantID] == nil {
		s.imports[tenantID] = map[string]fuelanalytics.Import{}
	}
	if s.transactions[tenantID] == nil {
		s.transactions[tenantID] = []fuelanalytics.Transaction{}
	}
}

func (s *isolatingFuelAnalytics) Summary(context.Context, string, time.Time, time.Time) (fuelanalytics.Summary, error) {
	return fuelanalytics.Summary{}, nil
}
func (s *isolatingFuelAnalytics) ByVehicle(context.Context, string, time.Time, time.Time) ([]fuelanalytics.VehicleRow, error) {
	return nil, nil
}
func (s *isolatingFuelAnalytics) ProbeSeries(_ context.Context, tenantID string, opts fuelanalytics.ProbeSeriesOpts) (fuelanalytics.ProbeSeries, error) {
	s.ensure(tenantID)
	if opts.VehicleID == "" {
		return fuelanalytics.ProbeSeries{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	return fuelanalytics.ProbeSeries{
		VehicleID: opts.VehicleID,
		Bucket:    "15m",
		Points:    []fuelanalytics.ProbeSeriesPoint{},
	}, nil
}

func (s *isolatingFuelAnalytics) ListMappings(_ context.Context, tenantID string) ([]fuelanalytics.SupplierMapping, error) {
	s.ensure(tenantID)
	out := make([]fuelanalytics.SupplierMapping, 0, len(s.byTenant[tenantID]))
	for _, m := range s.byTenant[tenantID] {
		out = append(out, m)
	}
	return out, nil
}

func (s *isolatingFuelAnalytics) GetMapping(_ context.Context, tenantID, id string) (fuelanalytics.SupplierMapping, error) {
	s.ensure(tenantID)
	m, ok := s.byTenant[tenantID][id]
	if !ok {
		return fuelanalytics.SupplierMapping{}, apperr.NotFound("supplier mapping")
	}
	return m, nil
}

func (s *isolatingFuelAnalytics) CreateMapping(_ context.Context, tenantID string, in fuelanalytics.CreateMappingInput) (fuelanalytics.SupplierMapping, error) {
	s.ensure(tenantID)
	m := fuelanalytics.SupplierMapping{
		ID: "fsm_" + tenantID + "_" + in.SupplierName, TenantID: tenantID,
		SupplierName: in.SupplierName, ColumnMap: in.ColumnMap,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if len(m.ColumnMap) == 0 {
		m.ColumnMap = fuelanalytics.DefaultMoroccoColumnMap
	}
	s.byTenant[tenantID][m.ID] = m
	return m, nil
}

func (s *isolatingFuelAnalytics) UpdateMapping(ctx context.Context, tenantID, id string, in fuelanalytics.UpdateMappingInput) (fuelanalytics.SupplierMapping, error) {
	m, err := s.GetMapping(ctx, tenantID, id)
	if err != nil {
		return m, err
	}
	if in.SupplierName != nil {
		m.SupplierName = *in.SupplierName
	}
	if in.ColumnMap != nil {
		m.ColumnMap = *in.ColumnMap
	}
	s.byTenant[tenantID][id] = m
	return m, nil
}

func (s *isolatingFuelAnalytics) DeleteMapping(_ context.Context, tenantID, id string) error {
	s.ensure(tenantID)
	if _, ok := s.byTenant[tenantID][id]; !ok {
		return apperr.NotFound("supplier mapping")
	}
	delete(s.byTenant[tenantID], id)
	return nil
}

func (s *isolatingFuelAnalytics) ImportCSV(_ context.Context, tenantID string, _ []byte, opts fuelanalytics.ImportOpts) (fuelanalytics.ImportResult, error) {
	s.ensure(tenantID)
	status := fuelanalytics.ImportStatusPreview
	if !opts.DryRun {
		status = fuelanalytics.ImportStatusCompleted
	}
	imp := fuelanalytics.Import{
		ID: "fim_" + tenantID, TenantID: tenantID, Status: status, DryRun: opts.DryRun,
		CreatedAt: time.Now().UTC(), Stats: fuelanalytics.ImportStats{Rows: 1, Created: 0},
	}
	if !opts.DryRun {
		imp.Stats.Created = 1
	}
	s.imports[tenantID][imp.ID] = imp
	return fuelanalytics.ImportResult{Import: imp}, nil
}

func (s *isolatingFuelAnalytics) ListImports(_ context.Context, tenantID string, _ int) ([]fuelanalytics.Import, error) {
	s.ensure(tenantID)
	out := make([]fuelanalytics.Import, 0, len(s.imports[tenantID]))
	for _, imp := range s.imports[tenantID] {
		out = append(out, imp)
	}
	return out, nil
}

func (s *isolatingFuelAnalytics) GetImport(_ context.Context, tenantID, id string) (fuelanalytics.Import, error) {
	s.ensure(tenantID)
	imp, ok := s.imports[tenantID][id]
	if !ok {
		return fuelanalytics.Import{}, apperr.NotFound("fuel import")
	}
	return imp, nil
}

func (s *isolatingFuelAnalytics) ListTransactions(_ context.Context, tenantID string, opts fuelanalytics.ListTransactionsOpts) ([]fuelanalytics.Transaction, error) {
	s.ensure(tenantID)
	out := make([]fuelanalytics.Transaction, 0, len(s.transactions[tenantID]))
	for _, tr := range s.transactions[tenantID] {
		if opts.VehicleID != "" && tr.VehicleID != opts.VehicleID {
			continue
		}
		if opts.Status != "" && tr.ReconciliationStatus != opts.Status {
			continue
		}
		out = append(out, tr)
	}
	return out, nil
}

func (s *isolatingFuelAnalytics) ReconciliationSummary(_ context.Context, tenantID string) (fuelanalytics.ReconciliationSummary, error) {
	s.ensure(tenantID)
	var rs fuelanalytics.ReconciliationSummary
	for _, tr := range s.transactions[tenantID] {
		rs.TotalTransactions++
		rs.TotalCostMad += tr.CostMad
		switch tr.ReconciliationStatus {
		case fuelanalytics.TransactionStatusUnmatched:
			rs.Unmatched++
			rs.UnmatchedCostMad += tr.CostMad
		case fuelanalytics.TransactionStatusMatched:
			rs.Matched++
		case fuelanalytics.TransactionStatusVolumeMismatch:
			rs.VolumeMismatch++
		case fuelanalytics.TransactionStatusDismissed:
			rs.Dismissed++
		}
	}
	return rs, nil
}

func (s *isolatingFuelAnalytics) DetectFillEvents(context.Context, string, time.Time, time.Time) (int, error) {
	return 0, nil
}

func (s *isolatingFuelAnalytics) MatchTransaction(_ context.Context, tenantID, transactionID, _ string) error {
	s.ensure(tenantID)
	for i, tr := range s.transactions[tenantID] {
		if tr.ID == transactionID {
			s.transactions[tenantID][i].ReconciliationStatus = fuelanalytics.TransactionStatusMatched
			return nil
		}
	}
	return apperr.NotFound("transaction")
}

func (s *isolatingFuelAnalytics) DismissTransaction(_ context.Context, tenantID, transactionID, _ string) error {
	s.ensure(tenantID)
	for i, tr := range s.transactions[tenantID] {
		if tr.ID == transactionID {
			s.transactions[tenantID][i].ReconciliationStatus = fuelanalytics.TransactionStatusDismissed
			return nil
		}
	}
	return apperr.NotFound("transaction")
}

func (s *isolatingFuelAnalytics) ListFraudExceptions(_ context.Context, tenantID string, opts fuelanalytics.ListFraudOpts) (fuelanalytics.FraudExceptionsResult, error) {
	s.ensure(tenantID)
	out := fuelanalytics.FraudExceptionsResult{
		Summary: fuelanalytics.FraudSummary{ByRisk: map[string]int{}, ByFlag: map[string]int{}},
		Items:   []fuelanalytics.FraudException{},
	}
	status := opts.Status
	if status == "" {
		status = fuelanalytics.FraudStatusOpen
	}
	for _, tr := range s.transactions[tenantID] {
		if opts.VehicleID != "" && tr.VehicleID != opts.VehicleID {
			continue
		}
		fraudStatus := tr.FraudStatus
		if fraudStatus == "" {
			fraudStatus = fuelanalytics.FraudStatusOpen
		}
		if status != "any" && fraudStatus != status {
			continue
		}
		score := fuelanalytics.ScoreTelematicsMatch(fuelanalytics.TelematicsMatchInput{
			ReconciliationStatus: tr.ReconciliationStatus,
			Liters:               tr.Liters,
			LoggedAt:             tr.LoggedAt,
			HasFill:              tr.ReconciliationStatus == fuelanalytics.TransactionStatusMatched,
			FillDetectedAt:       tr.LoggedAt,
			FillLinked:           tr.ReconciliationStatus == fuelanalytics.TransactionStatusMatched,
		})
		flags := fuelanalytics.EvaluateFraudFlags(fuelanalytics.FraudEvalContext{
			Policy:      fuelanalytics.DefaultSpendPolicy(tenantID),
			Score:       score,
			ReconStatus: tr.ReconciliationStatus,
			LoggedAt:    tr.LoggedAt,
			Liters:      tr.Liters,
		})
		if status == fuelanalytics.FraudStatusOpen && !fuelanalytics.IsOpenFraudCandidate(fraudStatus, tr.ReconciliationStatus, score, flags) {
			continue
		}
		risk := fuelanalytics.RiskFromFlags(flags, score)
		item := fuelanalytics.FraudException{
			TransactionID:        tr.ID,
			ImportID:             tr.ImportID,
			VehicleID:            tr.VehicleID,
			Plate:                tr.Plate,
			LoggedAt:             tr.LoggedAt,
			Liters:               tr.Liters,
			CostMad:              tr.CostMad,
			ReconciliationStatus: tr.ReconciliationStatus,
			TelematicsMatchScore: score,
			Risk:                 risk,
			Flags:                flags,
			FraudStatus:          fraudStatus,
		}
		out.Summary.OpenTotal++
		out.Summary.OpenCostMad += tr.CostMad
		out.Summary.ByRisk[risk]++
		for _, f := range flags {
			out.Summary.ByFlag[f]++
		}
		if opts.Risk != "" && opts.Risk != "all" && risk != opts.Risk {
			continue
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *isolatingFuelAnalytics) FraudSummary(ctx context.Context, tenantID string) (fuelanalytics.FraudSummary, error) {
	res, err := s.ListFraudExceptions(ctx, tenantID, fuelanalytics.ListFraudOpts{Status: fuelanalytics.FraudStatusOpen})
	if err != nil {
		return fuelanalytics.FraudSummary{}, err
	}
	return res.Summary, nil
}

func (s *isolatingFuelAnalytics) ResolveFraudException(_ context.Context, tenantID, transactionID, note, actorID string) error {
	s.ensure(tenantID)
	for i, tr := range s.transactions[tenantID] {
		if tr.ID == transactionID {
			now := time.Now().UTC()
			s.transactions[tenantID][i].FraudStatus = fuelanalytics.FraudStatusResolved
			s.transactions[tenantID][i].FraudResolveNote = note
			s.transactions[tenantID][i].FraudResolvedAt = &now
			s.transactions[tenantID][i].FraudResolvedBy = actorID
			return nil
		}
	}
	return apperr.NotFound("transaction")
}

func (s *isolatingFuelAnalytics) GetSpendPolicy(_ context.Context, tenantID string) (fuelanalytics.SpendPolicy, error) {
	return fuelanalytics.DefaultSpendPolicy(tenantID), nil
}

func (s *isolatingFuelAnalytics) UpsertSpendPolicy(_ context.Context, tenantID string, policy fuelanalytics.SpendPolicy) (fuelanalytics.SpendPolicy, error) {
	policy.TenantID = tenantID
	policy.UpdatedAt = time.Now().UTC()
	return policy, nil
}

func TestFuelImportsEntitlementAndIsolation(t *testing.T) {
	jwt := auth.NewJWTManager("fuel-import-test-secret", time.Hour)
	tokA, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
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
		"user_a": {"org_a": "Admin", "org_b": "Viewer"},
		"user_s": {"org_starter": "Admin"},
	}}
	svc := &isolatingFuelAnalytics{
		byTenant:     map[string]map[string]fuelanalytics.SupplierMapping{},
		imports:      map[string]map[string]fuelanalytics.Import{},
		transactions: map[string][]fuelanalytics.Transaction{},
	}
	svc.ensure("org_b")
	svc.byTenant["org_b"]["fsm_secret"] = fuelanalytics.SupplierMapping{
		ID: "fsm_secret", TenantID: "org_b", SupplierName: "Secret",
		ColumnMap: fuelanalytics.DefaultMoroccoColumnMap,
	}
	svc.imports["org_b"]["fim_secret"] = fuelanalytics.Import{
		ID: "fim_secret", TenantID: "org_b", Status: fuelanalytics.ImportStatusCompleted,
	}
	svc.transactions["org_b"] = append(svc.transactions["org_b"], fuelanalytics.Transaction{
		ID: "ftr_secret", TenantID: "org_b", ImportID: "fim_secret", VehicleID: "veh_secret",
		Plate: "SECRET123", ReconciliationStatus: fuelanalytics.TransactionStatusUnmatched, CreatedAt: time.Now().UTC(),
	})

	h := v1.NewHandler(v1.Dependencies{
		Auth:          jwt,
		Membership:    membership,
		Billing:       planBilling{planByTenant: map[string]string{"org_a": "professional", "org_b": "enterprise", "org_starter": "starter"}},
		FuelAnalytics: svc,
	})

	t.Run("starter forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/imports/template", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("template ok for pro", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/imports/template", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "date,plate,liters") {
			t.Fatalf("body %s", rec.Body.String())
		}
	})

	t.Run("mapping create and isolation", func(t *testing.T) {
		body := `{"supplierName":"Ostoul Morocco","columnMap":{"date":"date","plate":"plate","liters":"liters","costMad":"costMad"}}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/fuel/supplier-mappings", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status %d body %s", rec.Code, rec.Body.String())
		}

		listReq := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/supplier-mappings", nil)
		listReq.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		listRec := httptest.NewRecorder()
		h.ServeHTTP(listRec, listReq)
		var listBody struct {
			Items []fuelanalytics.SupplierMapping `json:"items"`
		}
		if err := json.Unmarshal(listRec.Body.Bytes(), &listBody); err != nil {
			t.Fatal(err)
		}
		for _, item := range listBody.Items {
			if item.ID == "fsm_secret" || item.TenantID == "org_b" {
				t.Fatalf("cross-tenant leak %+v", item)
			}
		}

		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/supplier-mappings/fsm_secret", nil)
		getReq.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		getRec := httptest.NewRecorder()
		h.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", getRec.Code)
		}
	})

	t.Run("dry-run import", func(t *testing.T) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("dryRun", "true")
		fw, err := mw.CreateFormFile("file", "fuel.csv")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte("date,plate,liters,costMad\n2026-08-01,ABC,10,100\n"))
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/v1/fuel/imports", &buf)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("import status %d body %s", rec.Code, rec.Body.String())
		}
		var out fuelanalytics.ImportResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if !out.DryRun || out.Status != fuelanalytics.ImportStatusPreview {
			t.Fatalf("unexpected result %+v", out)
		}

		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/imports/fim_secret", nil)
		getReq.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		getRec := httptest.NewRecorder()
		h.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for other tenant import, got %d", getRec.Code)
		}
	})

	t.Run("reconciliation transactions isolated", func(t *testing.T) {
		svc.transactions["org_a"] = append(svc.transactions["org_a"], fuelanalytics.Transaction{
			ID: "ftr_a", TenantID: "org_a", ImportID: "fim_org_a", VehicleID: "veh_a",
			Plate: "ABC123", ReconciliationStatus: fuelanalytics.TransactionStatusUnmatched, CreatedAt: time.Now().UTC(),
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/reconciliation/transactions", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Items []fuelanalytics.Transaction `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, item := range body.Items {
			if item.TenantID != "org_a" || item.ID == "ftr_secret" {
				t.Fatalf("cross-tenant leak %+v", item)
			}
		}
	})

	t.Run("fraud exceptions and resolve", func(t *testing.T) {
		svc.transactions["org_a"] = append(svc.transactions["org_a"], fuelanalytics.Transaction{
			ID: "ftr_fraud", TenantID: "org_a", ImportID: "fim_org_a", VehicleID: "veh_a",
			Plate: "ABC123", Liters: 40, CostMad: 500,
			ReconciliationStatus: fuelanalytics.TransactionStatusUnmatched,
			FraudStatus:          fuelanalytics.FraudStatusOpen,
			LoggedAt:             time.Now().UTC(),
			CreatedAt:            time.Now().UTC(),
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/fraud/exceptions", nil)
		req.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var listed fuelanalytics.FraudExceptionsResult
		if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
			t.Fatal(err)
		}
		if listed.Summary.OpenTotal < 1 || len(listed.Items) < 1 {
			t.Fatalf("expected open exceptions, got %+v", listed)
		}
		found := false
		for _, it := range listed.Items {
			if it.TransactionID == "ftr_fraud" {
				found = true
				if it.TelematicsMatchScore >= fuelanalytics.DefaultLowMatchThreshold {
					t.Fatalf("expected low match score, got %d", it.TelematicsMatchScore)
				}
			}
		}
		if !found {
			t.Fatal("missing ftr_fraud in exceptions")
		}

		resReq := httptest.NewRequest(http.MethodPost, "/api/v1/fuel/fraud/exceptions/ftr_fraud/resolve",
			strings.NewReader(`{"note":"ok"}`))
		resReq.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		resReq.Header.Set("Content-Type", "application/json")
		resRec := httptest.NewRecorder()
		h.ServeHTTP(resRec, resReq)
		if resRec.Code != http.StatusNoContent {
			t.Fatalf("resolve status %d body %s", resRec.Code, resRec.Body.String())
		}

		req2 := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/fraud/exceptions", nil)
		req2.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)
		var listed2 fuelanalytics.FraudExceptionsResult
		_ = json.Unmarshal(rec2.Body.Bytes(), &listed2)
		for _, it := range listed2.Items {
			if it.TransactionID == "ftr_fraud" {
				t.Fatal("resolved exception still in open queue")
			}
		}

		polReq := httptest.NewRequest(http.MethodGet, "/api/v1/fuel/fraud/policies", nil)
		polReq.Header.Set("Authorization", "Bearer "+tokA.AccessToken)
		polRec := httptest.NewRecorder()
		h.ServeHTTP(polRec, polReq)
		if polRec.Code != http.StatusOK {
			t.Fatalf("policy status %d", polRec.Code)
		}
	})
}

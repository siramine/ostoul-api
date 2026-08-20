package dispatchintel

import "testing"

func TestNormalizeEtaMode(t *testing.T) {
	if NormalizeEtaMode("") != EtaModeFreeFlow {
		t.Fatal("default free_flow")
	}
	if NormalizeEtaMode("traffic") != EtaModeTraffic {
		t.Fatal("traffic")
	}
	if NormalizeEtaMode("TRAFFIC_AWARE") != EtaModeTraffic {
		t.Fatal("alias")
	}
}

func TestDefaultRouteOptions_TrafficUnavailable(t *testing.T) {
	opts := DefaultRouteOptions(EtaModeTraffic)
	if opts.TrafficAwareAvailable || opts.TrafficAwareReason == "" || !opts.FreeFlowDefault {
		t.Fatalf("%+v", opts)
	}
	if opts.RoutingProvider != "osrm" {
		t.Fatalf("provider %s", opts.RoutingProvider)
	}
}

func TestBuildWeightRestriction(t *testing.T) {
	if c := BuildWeightRestriction(0, 1000); c.Status != StatusOK {
		t.Fatalf("%+v", c)
	}
	if c := BuildWeightRestriction(2000, 0); c.Status != StatusWarn {
		t.Fatalf("%+v", c)
	}
	if c := BuildWeightRestriction(2000, 1000); c.Status != StatusBlock {
		t.Fatalf("%+v", c)
	}
	if c := BuildWeightRestriction(1000, 2000); c.Status != StatusOK {
		t.Fatalf("%+v", c)
	}
}

func TestBuildProfitability(t *testing.T) {
	if p := BuildProfitability(0, 5, 0, "MAD"); p.Status != ProfitUnavailable {
		t.Fatalf("%+v", p)
	}
	p := BuildProfitability(10000, 2.5, 0, "MAD")
	if p.Status != ProfitCostOnly || p.EstimatedCost != 25 || p.DistanceKm != 10 {
		t.Fatalf("%+v", p)
	}
	p = BuildProfitability(10000, 2.5, 40, "MAD")
	if p.Status != ProfitMargin || p.Margin != 15 {
		t.Fatalf("%+v", p)
	}
}

func TestEvaluateRestrictionsIncludesBridgeUnavailable(t *testing.T) {
	rs := EvaluateRestrictions(500, 1000, "driving", true)
	found := false
	for _, r := range rs {
		if r.Code == CodeBridge && r.Status == StatusUnavailable {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", rs)
	}
}

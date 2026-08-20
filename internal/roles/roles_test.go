package roles

import "testing"

func TestAdminOnlyCapability(t *testing.T) {
	if !AdminOnlyCapability(PermImmobilizeApprove) || !AdminOnlyCapability(PermImmobilizePolicy) {
		t.Fatal("immobilize approve/policy should be admin-only")
	}
	if AdminOnlyCapability(PermImmobilizeRequest) || AdminOnlyCapability(PermExportsCreate) {
		t.Fatal("request/create should not be admin-only")
	}
}

func TestWriteEquivalentCapability(t *testing.T) {
	if !WriteEquivalentCapability(PermExportsCreate) || !WriteEquivalentCapability(PermImmobilizeRequest) {
		t.Fatal("expected write-equivalent keys")
	}
	if WriteEquivalentCapability(PermExportsDownload) {
		t.Fatal("download should not force write expansion")
	}
	if !WriteEquivalentCapability(PermVehiclesWrite) {
		t.Fatal(".write suffix should still expand")
	}
}

func TestCatalogIncludesGovernanceKeys(t *testing.T) {
	for _, key := range []string{
		PermExportsCreate, PermExportsDownload,
		PermImmobilizeRequest, PermImmobilizeApprove, PermImmobilizeRestore, PermImmobilizePolicy,
	} {
		if !ValidPermission(key) {
			t.Fatalf("missing catalog key %s", key)
		}
	}
}

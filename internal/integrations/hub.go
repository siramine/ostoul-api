package integrations

// ApiKeyTemplate is a scoped preset for machine credentials.
type ApiKeyTemplate struct {
	ID             string `json:"id"`
	TitleKey       string `json:"titleKey"`
	DescriptionKey string `json:"descriptionKey,omitempty"`
	Scopes         string `json:"scopes"`
	Recommended    bool   `json:"recommended,omitempty"`
}

// PartnerGuideSection is one block of the in-product partner doc.
type PartnerGuideSection struct {
	ID       string   `json:"id"`
	TitleKey string   `json:"titleKey"`
	BodyKey  string   `json:"bodyKey"`
	Items    []string `json:"items,omitempty"`
}

// PartnerGuide is the partner onboarding document served in-product.
type PartnerGuide struct {
	Version  string                `json:"version"`
	Sections []PartnerGuideSection `json:"sections"`
}

// ImportJobKind classifies a unified import history row.
type ImportJobKind string

const (
	ImportKindFuelCard   ImportJobKind = "fuel_card"
	ImportKindOnboarding ImportJobKind = "onboarding"
	ImportKindDispatch   ImportJobKind = "dispatch_jobs"
)

// ImportJob is one row in the unified import history feed.
type ImportJob struct {
	ID          string        `json:"id"`
	Kind        ImportJobKind `json:"kind"`
	Entity      string        `json:"entity,omitempty"`
	Status      string        `json:"status"`
	Label       string        `json:"label,omitempty"`
	Actor       string        `json:"actor,omitempty"`
	RowCount    int           `json:"rowCount,omitempty"`
	ErrorCount  int           `json:"errorCount,omitempty"`
	Entitlement string        `json:"entitlement,omitempty"`
	DetailPath  string        `json:"detailPath,omitempty"`
	CreatedAt   string        `json:"createdAt"`
}

// FailedDelivery is a recent failed webhook attempt for hub triage.
type FailedDelivery struct {
	ID          string `json:"id"`
	WebhookID   string `json:"webhookId"`
	WebhookName string `json:"webhookName,omitempty"`
	Event       string `json:"event"`
	HTTPStatus  *int   `json:"httpStatus,omitempty"`
	Attempts    int    `json:"attempts"`
	LastError   string `json:"lastError,omitempty"`
	AttemptedAt string `json:"attemptedAt"`
}

// HubSummary is the integration hub KPI strip.
type HubSummary struct {
	ApiKeyCount          int              `json:"apiKeyCount"`
	WebhookCount         int              `json:"webhookCount"`
	FailedDeliveryCount  int              `json:"failedDeliveryCount"`
	RecentFailed         []FailedDelivery `json:"recentFailed,omitempty"`
	HasApiKeys           bool             `json:"hasApiKeys"`
	HasFuelImportHistory bool             `json:"hasFuelImportHistory"`
	HasOnboardingImports bool             `json:"hasOnboardingImports"`
	HasDispatchImports   bool             `json:"hasDispatchImports"`
}

var apiKeyTemplateDefs = []ApiKeyTemplate{
	{
		ID:             "read_only",
		TitleKey:       "integrations.templates.readOnly",
		DescriptionKey: "integrations.templates.readOnlyDesc",
		Scopes:         "read",
		Recommended:    true,
	},
	{
		ID:             "read_write",
		TitleKey:       "integrations.templates.readWrite",
		DescriptionKey: "integrations.templates.readWriteDesc",
		Scopes:         "read,write",
	},
	{
		ID:             "dispatch",
		TitleKey:       "integrations.templates.dispatch",
		DescriptionKey: "integrations.templates.dispatchDesc",
		Scopes:         "read,write",
	},
	{
		ID:             "telemetry",
		TitleKey:       "integrations.templates.telemetry",
		DescriptionKey: "integrations.templates.telemetryDesc",
		Scopes:         "read",
	},
	{
		ID:             "admin",
		TitleKey:       "integrations.templates.admin",
		DescriptionKey: "integrations.templates.adminDesc",
		Scopes:         "read,write,admin",
	},
}

// BuildApiKeyTemplates returns scoped API key presets.
func BuildApiKeyTemplates() []ApiKeyTemplate {
	out := make([]ApiKeyTemplate, len(apiKeyTemplateDefs))
	copy(out, apiKeyTemplateDefs)
	return out
}

// BuildPartnerGuide returns the in-product partner onboarding document.
func BuildPartnerGuide() PartnerGuide {
	return PartnerGuide{
		Version: "1",
		Sections: []PartnerGuideSection{
			{
				ID:       "auth",
				TitleKey: "integrations.guide.authTitle",
				BodyKey:  "integrations.guide.authBody",
				Items: []string{
					"integrations.guide.authItem1",
					"integrations.guide.authItem2",
					"integrations.guide.authItem3",
				},
			},
			{
				ID:       "headers",
				TitleKey: "integrations.guide.headersTitle",
				BodyKey:  "integrations.guide.headersBody",
				Items: []string{
					"integrations.guide.headersItem1",
					"integrations.guide.headersItem2",
					"integrations.guide.headersItem3",
				},
			},
			{
				ID:       "webhooks",
				TitleKey: "integrations.guide.webhooksTitle",
				BodyKey:  "integrations.guide.webhooksBody",
				Items: []string{
					"integrations.guide.webhooksItem1",
					"integrations.guide.webhooksItem2",
					"integrations.guide.webhooksItem3",
					"integrations.guide.webhooksItem4",
				},
			},
			{
				ID:       "scopes",
				TitleKey: "integrations.guide.scopesTitle",
				BodyKey:  "integrations.guide.scopesBody",
				Items: []string{
					"integrations.guide.scopesItem1",
					"integrations.guide.scopesItem2",
					"integrations.guide.scopesItem3",
				},
			},
			{
				ID:       "limits",
				TitleKey: "integrations.guide.limitsTitle",
				BodyKey:  "integrations.guide.limitsBody",
			},
			{
				ID:       "support",
				TitleKey: "integrations.guide.supportTitle",
				BodyKey:  "integrations.guide.supportBody",
			},
		},
	}
}

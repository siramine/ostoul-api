package stripeclient

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client talks to Stripe REST over HTTPS (no SDK).
type Client struct {
	SecretKey string
	HTTP      *http.Client
	BaseURL   string // override for tests
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (c *Client) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://api.stripe.com"
}

// CreateCheckoutSession opens a subscription Checkout Session.
func (c *Client) CreateCheckoutSession(ctx context.Context, params CheckoutParams) (string, string, error) {
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("success_url", params.SuccessURL)
	form.Set("cancel_url", params.CancelURL)
	form.Set("line_items[0][price]", params.PriceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("client_reference_id", params.TenantID)
	form.Set("metadata[tenant_id]", params.TenantID)
	form.Set("metadata[plan]", params.Plan)
	form.Set("subscription_data[metadata][tenant_id]", params.TenantID)
	form.Set("subscription_data[metadata][plan]", params.Plan)
	if params.CustomerID != "" {
		form.Set("customer", params.CustomerID)
	} else if params.CustomerEmail != "" {
		form.Set("customer_email", params.CustomerEmail)
	}
	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := c.postForm(ctx, "/v1/checkout/sessions", form, &out); err != nil {
		return "", "", err
	}
	if out.URL == "" {
		return "", "", fmt.Errorf("stripe checkout: empty url")
	}
	return out.ID, out.URL, nil
}

// CreatePortalSession opens the Customer Billing Portal.
func (c *Client) CreatePortalSession(ctx context.Context, customerID, returnURL string) (string, error) {
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("return_url", returnURL)
	var out struct {
		URL string `json:"url"`
	}
	if err := c.postForm(ctx, "/v1/billing_portal/sessions", form, &out); err != nil {
		return "", err
	}
	if out.URL == "" {
		return "", fmt.Errorf("stripe portal: empty url")
	}
	return out.URL, nil
}

// CheckoutParams configures a Checkout Session.
type CheckoutParams struct {
	TenantID      string
	Plan          string
	PriceID       string
	SuccessURL    string
	CancelURL     string
	CustomerID    string
	CustomerEmail string
}

func (c *Client) postForm(ctx context.Context, path string, form url.Values, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.SecretKey, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("stripe %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dest == nil {
		return nil
	}
	return json.Unmarshal(raw, dest)
}

// Event is a minimal Stripe webhook envelope.
type Event struct {
	ID   string          `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// DataObject unwraps event.data.object.
type DataObject struct {
	Object json.RawMessage `json:"object"`
}

// VerifyWebhookSignature validates Stripe-Signature (v1).
func VerifyWebhookSignature(payload []byte, header, secret string, tolerance time.Duration) error {
	if secret == "" {
		return fmt.Errorf("webhook secret not configured")
	}
	if header == "" {
		return fmt.Errorf("missing Stripe-Signature")
	}
	var timestamp string
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			timestamp = v
		case "v1":
			sigs = append(sigs, v)
		}
	}
	if timestamp == "" || len(sigs) == 0 {
		return fmt.Errorf("invalid Stripe-Signature")
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid webhook timestamp")
	}
	if tolerance <= 0 {
		tolerance = 5 * time.Minute
	}
	if d := time.Since(time.Unix(ts, 0)); d > tolerance || d < -tolerance {
		return fmt.Errorf("webhook timestamp outside tolerance")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	expect := hex.EncodeToString(mac.Sum(nil))
	for _, s := range sigs {
		if hmac.Equal([]byte(expect), []byte(s)) {
			return nil
		}
	}
	return fmt.Errorf("webhook signature mismatch")
}

// ParseEvent unmarshals a verified webhook payload.
func ParseEvent(payload []byte) (Event, error) {
	var ev Event
	if err := json.Unmarshal(payload, &ev); err != nil {
		return Event{}, err
	}
	return ev, nil
}

// UnwrapObject returns event.data.object bytes.
func UnwrapObject(ev Event) (json.RawMessage, error) {
	var data DataObject
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		return nil, err
	}
	return data.Object, nil
}

package dbmx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pkg/errors"
)

func TestPlanRequired(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"success":false,"message":"plan_required","status_code":402}`))
	}))
	defer srv.Close()

	c := NewClient(Credentials{BaseURL: srv.URL, AccessToken: "token"})
	_, err := c.Chat(context.Background(), ChatReq{})
	if !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("want ErrPlanRequired, got %v", err)
	}
}

// TestCheckoutSendsInterval: checkout bodies carry the billing period, and
// GetPrices decodes the server's prices.
func TestCheckoutSendsInterval(t *testing.T) {
	bodies := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies[r.URL.Path] = string(b)
		if r.URL.Path == "/api/v1/billing/prices" {
			_, _ = w.Write([]byte(`{"success":true,"data":{"pro":{"month":{"amount":500,"currency":"USD"},"year":null},"team":{"month":{"amount":750,"currency":"USD"},"year":{"amount":8100,"currency":"USD"}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"url":"https://pay.test"}}`))
	}))
	defer srv.Close()
	c := NewClient(Credentials{BaseURL: srv.URL, AccessToken: "token"})
	ctx := context.Background()

	if _, err := c.CreateCheckout(ctx, "pro", "month"); err != nil {
		t.Fatal(err)
	}
	if got := bodies["/api/v1/billing/checkout"]; got != `{"plan":"pro","interval":"month"}` {
		t.Errorf("checkout body = %s", got)
	}
	if _, err := c.CreateTeamCheckout(ctx, "o1", "year"); err != nil {
		t.Fatal(err)
	}
	if got := bodies["/api/v1/billing/team/checkout"]; got != `{"org_id":"o1","interval":"year"}` {
		t.Errorf("team checkout body = %s", got)
	}

	p, err := c.GetPrices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Pro.Month == nil || p.Pro.Month.Amount != 500 || p.Pro.Year != nil || p.Team.Year == nil || p.Team.Year.Amount != 8100 {
		t.Errorf("prices = %+v", p)
	}
}

// TestChatWithoutChoices: a 200 with no choices is an error, not a panic.
func TestChatWithoutChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":"c1","choices":[]}}`))
	}))
	defer srv.Close()
	c := NewClient(Credentials{BaseURL: srv.URL, AccessToken: "token"})
	if _, err := c.Chat(context.Background(), ChatReq{}); err == nil {
		t.Fatal("want an error for an answer with no choices")
	}
}

// TestAILimitErrors: the two AI 429s get their own errors, any other 429 stays
// an APIError, and Chat sends the schema context.
func TestAILimitErrors(t *testing.T) {
	var body string
	status, msg := http.StatusTooManyRequests, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"success":true,"data":{"id":"c1","choices":[{"message":{"role":"assistant","content":"a"}}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false,"message":"` + msg + `","status_code":429}`))
	}))
	defer srv.Close()
	c := NewClient(Credentials{BaseURL: srv.URL, AccessToken: "token"})
	ctx := context.Background()

	msg = "ai_budget_exceeded"
	if _, err := c.Chat(ctx, ChatReq{}); !errors.Is(err, ErrAIBudgetExceeded) {
		t.Errorf("want ErrAIBudgetExceeded, got %v", err)
	}
	msg = "ai_rate_limited"
	if _, err := c.Chat(ctx, ChatReq{}); !errors.Is(err, ErrAIRateLimited) {
		t.Errorf("want ErrAIRateLimited, got %v", err)
	}
	msg = "Too many invites"
	_, err := c.Chat(ctx, ChatReq{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 429 || errors.Is(err, ErrAIBudgetExceeded) || errors.Is(err, ErrAIRateLimited) {
		t.Errorf("want plain 429 APIError, got %v", err)
	}

	status = http.StatusOK
	if _, err := c.Chat(ctx, ChatReq{Model: "m1", SchemaContext: "S", Messages: []Message{{Role: "user", Content: "q"}}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"schema_context":"S"`) {
		t.Errorf("body = %s", body)
	}
}

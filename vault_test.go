package dbmx

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVaultClient(t *testing.T) {
	var method, path, query string
	var body []byte
	status, reply := http.StatusOK, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, query = r.Method, r.URL.Path, r.URL.RawQuery
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	c := NewClient(Credentials{BaseURL: srv.URL, AccessToken: "token"})
	ctx := context.Background()

	reply = `{"success":true,"data":{"items":[{"item_id":"i","version":2,"blob":"eA==","deleted":false,"seq":9}],"seq":9,"more":true},"status_code":200}`
	page, err := c.ListVaultItems(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || path != "/api/v1/vault/items" || query != "since=7" {
		t.Fatalf("got %s %s?%s", method, path, query)
	}
	if page.Seq != 9 || !page.More || len(page.Items) != 1 || !bytes.Equal(page.Items[0].Blob, []byte("x")) || page.Items[0].Version != 2 {
		t.Fatalf("page %+v", page)
	}

	reply = `{"success":true,"data":{"item_id":"i","version":1,"blob":"eA==","deleted":false,"seq":10},"status_code":200}`
	out, err := c.PutOrgItem(ctx, "o", VaultItem{ItemID: "i", Version: 1, Blob: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut || path != "/api/v1/orgs/o/items" || out.Seq != 10 {
		t.Fatalf("got %s %s, seq %d", method, path, out.Seq)
	}
	var sent map[string]any
	if err := json.Unmarshal(body, &sent); err != nil || sent["blob"] != "eA==" || sent["item_id"] != "i" {
		t.Fatalf("sent %s", body)
	}

	reply = `{"success":true,"data":{"sealed_key":"azE=","sealed_by":"u1"},"status_code":200}`
	if k, err := c.GetOrgKey(ctx, "o"); err != nil || string(k.SealedKey) != "k1" || k.SealedBy != "u1" || path != "/api/v1/orgs/o/key" {
		t.Fatalf("org key %+v, %v, %s", k, err, path)
	}
	reply = `{"success":true,"data":true,"status_code":200}`
	if err := c.PutOrgKey(ctx, "o", "u", []byte("k1")); err != nil || path != "/api/v1/orgs/o/keys" {
		t.Fatalf("put org key %v, %s", err, path)
	}
	if err := json.Unmarshal(body, &sent); err != nil || sent["holder_user_id"] != "u" || sent["sealed_key"] != "azE=" {
		t.Fatalf("sent %s", body)
	}

	status, reply = http.StatusConflict, `{"success":false,"message":"the share has a newer version","status_code":409}`
	_, err = c.PutVaultItem(ctx, VaultItem{ItemID: "i", Version: 1, Blob: []byte("x")})
	if !IsStale(err) || IsNotFound(err) {
		t.Fatalf("409: stale %v, not found %v (%v)", IsStale(err), IsNotFound(err), err)
	}
	status, reply = http.StatusNotFound, `{"success":false,"message":"no vault key","status_code":404}`
	_, err = c.GetVaultKey(ctx)
	if !IsNotFound(err) || IsStale(err) {
		t.Fatalf("404: not found %v, stale %v (%v)", IsNotFound(err), IsStale(err), err)
	}
	if IsStale(nil) || IsNotFound(nil) {
		t.Fatal("nil error matched")
	}
}

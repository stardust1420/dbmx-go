package dbmx

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
)

// The vault holds the caller's Personal connections, and org items an org's
// connection records, as items the app encrypted. A write must carry the
// next version (1 for a new item); a stale one fails with IsStale. A deleted
// item carries no blob, and is final.

type VaultItem struct {
	ItemID    string    `json:"item_id"`
	Version   int64     `json:"version"`
	Blob      []byte    `json:"blob,omitempty"`
	Deleted   bool      `json:"deleted"`
	Seq       int64     `json:"seq"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ItemPage is one page of the items changed after a cursor; Seq is the
// cursor to send next, and More says another page follows.
type ItemPage struct {
	Items []VaultItem `json:"items"`
	Seq   int64       `json:"seq"`
	More  bool        `json:"more"`
}

type sealedKey struct {
	SealedKey []byte `json:"sealed_key"`
}

func apiStatus(err error) int {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status
	}
	return 0
}

// IsStale reports a 409: a write whose version isn't next, or a key that
// already exists (re-read it).
func IsStale(err error) bool { return apiStatus(err) == http.StatusConflict }

// IsNotFound reports a 404, such as no vault or org key yet.
func IsNotFound(err error) bool { return apiStatus(err) == http.StatusNotFound }

func sinceQuery(since int64) string { return "?since=" + strconv.FormatInt(since, 10) }

func (c *Client) GetVaultKey(ctx context.Context) ([]byte, error) {
	out, err := call[sealedKey](ctx, c, GET, "/api/v1/vault/key", nil, "get vault key")
	return out.SealedKey, err
}

func (c *Client) PutVaultKey(ctx context.Context, sealed []byte) error {
	_, err := call[bool](ctx, c, PUT, "/api/v1/vault/key", sealedKey{SealedKey: sealed}, "put vault key")
	return err
}

func (c *Client) ListVaultItems(ctx context.Context, since int64) (ItemPage, error) {
	return call[ItemPage](ctx, c, GET, "/api/v1/vault/items"+sinceQuery(since), nil, "list vault items")
}

func (c *Client) PutVaultItem(ctx context.Context, it VaultItem) (VaultItem, error) {
	return call[VaultItem](ctx, c, PUT, "/api/v1/vault/items", it, "put vault item")
}

// OrgKey is the org key sealed to the caller, and the user who sealed it.
type OrgKey struct {
	SealedKey []byte `json:"sealed_key"`
	SealedBy  string `json:"sealed_by"`
}

// GetOrgKey returns the org key sealed to the caller.
func (c *Client) GetOrgKey(ctx context.Context, orgID string) (OrgKey, error) {
	return call[OrgKey](ctx, c, GET, orgPath(orgID, "key"), nil, "get org key")
}

// PutOrgKey saves the org key sealed to holderUserID; the owner only.
func (c *Client) PutOrgKey(ctx context.Context, orgID, holderUserID string, sealed []byte) error {
	body := struct {
		HolderUserID string `json:"holder_user_id"`
		SealedKey    []byte `json:"sealed_key"`
	}{holderUserID, sealed}
	_, err := call[bool](ctx, c, PUT, orgPath(orgID, "keys"), body, "put org key")
	return err
}

func (c *Client) ListOrgItems(ctx context.Context, orgID string, since int64) (ItemPage, error) {
	return call[ItemPage](ctx, c, GET, orgPath(orgID, "items")+sinceQuery(since), nil, "list org items")
}

func (c *Client) PutOrgItem(ctx context.Context, orgID string, it VaultItem) (VaultItem, error) {
	return call[VaultItem](ctx, c, PUT, orgPath(orgID, "items"), it, "put org item")
}

package handlers

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"

	"passbookii/crypto"
	"passbookii/middleware"
	"passbookii/models"
)

// mcpVersion is advertised to MCP clients.
const mcpVersion = "1.0.0"

// ---------------------------------------------------------------------------
// Tool schemas
// ---------------------------------------------------------------------------

type listItemsInput struct {
	Query    string `json:"query,omitempty" jsonschema:"case-insensitive substring to match against title, username, url or notes"`
	Category string `json:"category,omitempty" jsonschema:"only return items in this category id (e.g. social, email, work)"`
	Favorite bool   `json:"favorite,omitempty" jsonschema:"only return items marked as favorite"`
	Limit    int    `json:"limit,omitempty" jsonschema:"max number of items to return (default 25, max 100)"`
	Offset   int    `json:"offset,omitempty" jsonschema:"number of items to skip, for pagination"`
}

type itemIDInput struct {
	ID uint `json:"id" jsonschema:"the numeric id of the vault item"`
}

type createItemInput struct {
	Title    string            `json:"title" jsonschema:"the display name of the credential, e.g. GitHub"`
	Username string            `json:"username,omitempty" jsonschema:"the username or email used to sign in"`
	Password string            `json:"password,omitempty" jsonschema:"the password or secret value to store (encrypted at rest)"`
	TOTP     string            `json:"totp,omitempty" jsonschema:"the account's TOTP secret: a Base32 secret or an otpauth:// URI"`
	Extra    map[string]string `json:"extra,omitempty" jsonschema:"additional secret fields such as api_key or api_secret"`
	URL      string            `json:"url,omitempty" jsonschema:"the website or login url"`
	Notes    string            `json:"notes,omitempty" jsonschema:"free-form notes"`
	Category string            `json:"category,omitempty" jsonschema:"category id, defaults to uncategorized"`
}

type updateItemInput struct {
	ID       uint              `json:"id" jsonschema:"the id of the item to update"`
	Title    *string           `json:"title,omitempty"`
	Username *string           `json:"username,omitempty"`
	Password *string           `json:"password,omitempty" jsonschema:"if set, replaces the stored password"`
	TOTP     *string           `json:"totp,omitempty" jsonschema:"if set, replaces the TOTP secret (empty string clears it)"`
	Extra    map[string]string `json:"extra,omitempty" jsonschema:"if provided, replaces all extra fields ({} clears them)"`
	URL      *string           `json:"url,omitempty"`
	Notes    *string           `json:"notes,omitempty"`
	Category *string           `json:"category,omitempty"`
	Favorite *bool             `json:"favorite,omitempty"`
}

type saveCredentialInput struct {
	Title    string            `json:"title" jsonschema:"the credential name; an existing entry with the same title is updated, otherwise a new one is created"`
	Username string            `json:"username,omitempty"`
	Password string            `json:"password,omitempty"`
	TOTP     string            `json:"totp,omitempty"`
	Extra    map[string]string `json:"extra,omitempty"`
	URL      string            `json:"url,omitempty"`
	Notes    string            `json:"notes,omitempty"`
	Category string            `json:"category,omitempty"`
}

type generatePasswordInput struct {
	Length  int   `json:"length,omitempty" jsonschema:"password length, between 6 and 128 (default 20)"`
	Lower   *bool `json:"lower,omitempty" jsonschema:"include lowercase letters (default true)"`
	Upper   *bool `json:"upper,omitempty" jsonschema:"include uppercase letters (default true)"`
	Digits  *bool `json:"digits,omitempty" jsonschema:"include digits (default true)"`
	Symbols *bool `json:"symbols,omitempty" jsonschema:"include symbols (default true)"`
}

// Output views -----------------------------------------------------------------

type itemSummary struct {
	ID          uint   `json:"id"`
	Title       string `json:"title"`
	Username    string `json:"username,omitempty"`
	URL         string `json:"url,omitempty"`
	Category    string `json:"category"`
	Favorite    bool   `json:"favorite"`
	HasPassword bool   `json:"has_password"`
	HasTOTP     bool   `json:"has_totp"`
	HasExtra    bool   `json:"has_extra"`
	HasNotes    bool   `json:"has_notes"`
	UpdatedAt   string `json:"updated_at"`
}

type itemDetail struct {
	itemSummary
	Password string            `json:"password"`
	TOTP     string            `json:"totp,omitempty"`
	Extra    map[string]string `json:"extra,omitempty"`
	Notes    string            `json:"notes,omitempty"`
}

// listResult is deliberately compact: `list_items` never returns notes or
// secrets, and it caps how much it returns so a large vault cannot blow up the
// model's context.
const (
	defaultListLimit = 25
	maxListLimit     = 100
	maxSummaryURL    = 200
	maxDetailNotes   = 8000
)

type listResult struct {
	Total   int64         `json:"total"`
	Count   int           `json:"count"`
	Offset  int           `json:"offset"`
	Limit   int           `json:"limit"`
	HasMore bool          `json:"has_more"`
	Items   []itemSummary `json:"items"`
}

// truncateRunes shortens s to at most n runes, marking that it was cut.
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func summarize(it models.VaultItem) itemSummary {
	return itemSummary{
		ID:          it.ID,
		Title:       it.Title,
		Username:    it.Username,
		URL:         truncateRunes(it.URL, maxSummaryURL),
		Category:    it.Category,
		Favorite:    it.Favorite,
		HasPassword: it.CipherPassword != "",
		HasTOTP:     it.CipherTOTP != "",
		HasExtra:    it.CipherExtra != "",
		HasNotes:    it.Notes != "",
		UpdatedAt:   it.UpdatedAt.Format(time.RFC3339),
	}
}

func textResult(v any) *mcp.CallToolResult {
	// Compact (not indented) JSON keeps tool results small in the model context.
	b, err := json.Marshal(v)
	if err != nil {
		b = []byte(`{"error":"failed to encode result"}`)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}

// ---------------------------------------------------------------------------
// HTTP wiring
// ---------------------------------------------------------------------------

// userIDFromRequest authenticates an MCP request via its Bearer token.
func (h *Handler) userIDFromRequest(r *http.Request) (uint, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return 0, false
	}
	claims, err := middleware.ParseAccessToken(h.Cfg.JWTSecret, strings.TrimPrefix(header, "Bearer "))
	if err != nil {
		return 0, false
	}
	return claims.UserID, true
}

// MCPHandler returns the streamable-HTTP MCP endpoint. Each request is bound to
// the user identified by its Bearer token, so the server is stateless.
func (h *Handler) MCPHandler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		userID, ok := h.userIDFromRequest(r)
		if !ok {
			return nil
		}
		return h.buildMCPServer(userID)
	}, &mcp.StreamableHTTPOptions{
		// Stateless: every request re-authenticates and re-binds to its token,
		// so one user can never inherit another user's session.
		Stateless: true,
		// Auth is enforced with a Bearer token; DNS-rebinding protection would
		// break deployments behind a reverse proxy, so it is turned off here.
		DisableLocalhostProtection: true,
	})
}

// buildMCPServer creates a vault-scoped MCP server. It is exported for testing.
func (h *Handler) buildMCPServer(userID uint) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:        "passbookii",
		Title:       "Passbookii Vault",
		Description: "Read and manage the authenticated user's password vault.",
		Version:     mcpVersion,
	}, &mcp.ServerOptions{
		Instructions: "Tools for the authenticated Passbookii vault. list_items returns compact, paginated summaries (default 25) and never includes secrets or notes: page with limit/offset, and call get_item only for the specific entry you need. Passwords and TOTP secrets are sensitive — reveal them only when the user explicitly asks. Prefer generate_password when creating credentials.",
	})

	roTrue, roFalse := true, false
	destructive := true
	additive := false

	// list_items ------------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_items",
		Title:       "List vault items",
		Description: "List stored credentials as compact summaries (no passwords, TOTP secrets or notes). Supports a search query, category/favorite filters and pagination via limit/offset. Use get_item for the secrets of a single entry.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roTrue, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listItemsInput) (*mcp.CallToolResult, any, error) {
		res, err := h.mcpListItems(userID, in)
		if err != nil {
			return nil, nil, err
		}
		return textResult(res), nil, nil
	})

	// get_item --------------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_item",
		Title:       "Get vault item",
		Description: "Fetch a single credential by id, including its decrypted password and TOTP secret. The result is sensitive.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roTrue, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in itemIDInput) (*mcp.CallToolResult, any, error) {
		item, err := h.mcpGetItem(userID, in.ID)
		if err != nil {
			return nil, nil, err
		}
		return textResult(item), nil, nil
	})

	// get_totp_code ---------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_totp_code",
		Title:       "Get current TOTP code",
		Description: "Compute the current 6-digit TOTP code for a vault item, together with the seconds until it expires. Use it to complete a login that needs password + code.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roTrue, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in itemIDInput) (*mcp.CallToolResult, any, error) {
		code, remaining, err := h.mcpTOTPCode(userID, in.ID)
		if err != nil {
			return nil, nil, err
		}
		return textResult(map[string]any{"id": in.ID, "code": code, "seconds_remaining": remaining}), nil, nil
	})

	// create_item -----------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_item",
		Title:       "Create vault item",
		Description: "Create a new credential in the vault. The password is encrypted before storage.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roFalse, DestructiveHint: &additive, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in createItemInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Title) == "" {
			return nil, nil, fmt.Errorf("title is required")
		}
		item, err := h.mcpCreateItem(userID, in)
		if err != nil {
			return nil, nil, err
		}
		return textResult(item), nil, nil
	})

	// update_item -----------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_item",
		Title:       "Update vault item",
		Description: "Update fields of an existing credential. Only provided fields are changed.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roFalse, DestructiveHint: &destructive, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in updateItemInput) (*mcp.CallToolResult, any, error) {
		item, err := h.mcpUpdateItem(userID, in)
		if err != nil {
			return nil, nil, err
		}
		return textResult(item), nil, nil
	})

	// save_credential -------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "save_credential",
		Title:       "Save a credential or secret (upsert)",
		Description: "Idempotent save: updates the item with the same title if it exists, otherwise creates it. Use this to persist credentials and secrets found during a task without creating duplicates. Extra holds additional secret fields such as API key/secret.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roFalse, DestructiveHint: &destructive, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in saveCredentialInput) (*mcp.CallToolResult, any, error) {
		res, err := h.mcpSaveCredential(userID, in)
		if err != nil {
			return nil, nil, err
		}
		return textResult(res), nil, nil
	})

	// delete_item -----------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "delete_item",
		Title:       "Delete vault item",
		Description: "Permanently delete a credential by id. This cannot be undone.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roFalse, DestructiveHint: &destructive, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in itemIDInput) (*mcp.CallToolResult, any, error) {
		if err := h.mcpDeleteItem(userID, in.ID); err != nil {
			return nil, nil, err
		}
		return textResult(map[string]any{"deleted": true, "id": in.ID}), nil, nil
	})

	// generate_password -----------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "generate_password",
		Title:       "Generate a strong password",
		Description: "Generate a cryptographically secure random password. Does not touch the vault.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roTrue, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in generatePasswordInput) (*mcp.CallToolResult, any, error) {
		pw, err := generateRandomPassword(in)
		if err != nil {
			return nil, nil, err
		}
		return textResult(map[string]any{"password": pw, "length": len(pw)}), nil, nil
	})

	// list_categories -------------------------------------------------------
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_categories",
		Title:       "List categories",
		Description: "List the vault categories with the number of items in each.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: roTrue, OpenWorldHint: &roFalse},
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		type row struct {
			Category string `json:"category"`
			Count    int64  `json:"count"`
		}
		var rows []row
		if err := h.DB.Model(&models.VaultItem{}).
			Select("category, COUNT(*) as count").
			Where("user_id = ?", userID).
			Group("category").
			Order("count desc").
			Scan(&rows).Error; err != nil {
			return nil, nil, err
		}
		return textResult(map[string]any{"categories": rows}), nil, nil
	})

	return server
}

// ---------------------------------------------------------------------------
// Data access for tools
// ---------------------------------------------------------------------------

func (h *Handler) mcpListItems(userID uint, in listItemsInput) (listResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	offset := in.Offset
	if offset < 0 {
		offset = 0
	}

	// Build the filter twice so COUNT is not affected by limit/offset.
	filter := func(db *gorm.DB) *gorm.DB {
		db = db.Where("user_id = ?", userID)
		if s := strings.TrimSpace(in.Query); s != "" {
			like := "%" + strings.ToLower(s) + "%"
			db = db.Where("LOWER(title) LIKE ? OR LOWER(username) LIKE ? OR LOWER(url) LIKE ? OR LOWER(notes) LIKE ?", like, like, like, like)
		}
		if in.Category != "" {
			db = db.Where("category = ?", in.Category)
		}
		if in.Favorite {
			db = db.Where("favorite = ?", true)
		}
		return db
	}

	var total int64
	if err := filter(h.DB.Model(&models.VaultItem{})).Count(&total).Error; err != nil {
		return listResult{}, err
	}

	var rows []models.VaultItem
	if err := filter(h.DB.Model(&models.VaultItem{})).
		Order("favorite desc, updated_at desc").
		Limit(limit).Offset(offset).
		Find(&rows).Error; err != nil {
		return listResult{}, err
	}

	out := make([]itemSummary, 0, len(rows))
	for _, it := range rows {
		out = append(out, summarize(it))
	}
	return listResult{
		Total:   total,
		Count:   len(out),
		Offset:  offset,
		Limit:   limit,
		HasMore: int64(offset+len(out)) < total,
		Items:   out,
	}, nil
}

func (h *Handler) mcpGetItem(userID, id uint) (itemDetail, error) {
	item, ok := h.findOwnedItem(userID, id)
	if !ok {
		return itemDetail{}, fmt.Errorf("item %d not found", id)
	}
	dek, err := h.userDEK(userID)
	if err != nil {
		return itemDetail{}, fmt.Errorf("failed to load encryption key")
	}
	password := ""
	if item.CipherPassword != "" {
		plain, err := crypto.Decrypt(dek, item.CipherPassword)
		if err != nil {
			return itemDetail{}, fmt.Errorf("failed to decrypt password")
		}
		password = string(plain)
	}
	totpSecret := ""
	if item.CipherTOTP != "" {
		plain, err := crypto.Decrypt(dek, item.CipherTOTP)
		if err != nil {
			return itemDetail{}, fmt.Errorf("failed to decrypt totp")
		}
		totpSecret = string(plain)
	}
	return itemDetail{
		itemSummary: summarize(item),
		Password:    password,
		TOTP:        totpSecret,
		Extra:       decryptExtraJSON(dek, item.CipherExtra),
		Notes:       truncateRunes(item.Notes, maxDetailNotes),
	}, nil
}

// mcpTOTPCode decrypts an item's TOTP secret and returns the current code.
func (h *Handler) mcpTOTPCode(userID, id uint) (string, int, error) {
	item, ok := h.findOwnedItem(userID, id)
	if !ok {
		return "", 0, fmt.Errorf("item %d not found", id)
	}
	if item.CipherTOTP == "" {
		return "", 0, fmt.Errorf("item %d has no TOTP secret", id)
	}
	dek, err := h.userDEK(userID)
	if err != nil {
		return "", 0, fmt.Errorf("failed to load encryption key")
	}
	plain, err := crypto.Decrypt(dek, item.CipherTOTP)
	if err != nil {
		return "", 0, fmt.Errorf("failed to decrypt totp")
	}
	code, remaining, err := currentTOTP(string(plain), time.Now())
	if err != nil {
		return "", 0, fmt.Errorf("failed to generate code: %w", err)
	}
	return code, remaining, nil
}

func (h *Handler) mcpCreateItem(userID uint, in createItemInput) (itemSummary, error) {
	dek, err := h.userDEK(userID)
	if err != nil {
		return itemSummary{}, fmt.Errorf("failed to load encryption key")
	}
	cipherPwd, err := crypto.Encrypt(dek, []byte(in.Password))
	if err != nil {
		return itemSummary{}, fmt.Errorf("failed to encrypt password")
	}
	category := strings.TrimSpace(in.Category)
	if category == "" {
		category = "uncategorized"
	}
	item := models.VaultItem{
		UserID:         userID,
		Title:          strings.TrimSpace(in.Title),
		Username:       in.Username,
		URL:            in.URL,
		Notes:          in.Notes,
		Category:       category,
		CipherPassword: cipherPwd,
	}
	if trimmed := strings.TrimSpace(in.TOTP); trimmed != "" {
		cipherTotp, err := crypto.Encrypt(dek, []byte(trimmed))
		if err != nil {
			return itemSummary{}, fmt.Errorf("failed to encrypt totp")
		}
		item.CipherTOTP = cipherTotp
	}
	if len(in.Extra) > 0 {
		cipherExtra, err := encryptExtraJSON(dek, in.Extra)
		if err != nil {
			return itemSummary{}, fmt.Errorf("failed to encrypt extra fields")
		}
		item.CipherExtra = cipherExtra
	}
	if err := h.DB.Create(&item).Error; err != nil {
		return itemSummary{}, fmt.Errorf("failed to create item")
	}
	return summarize(item), nil
}

func (h *Handler) mcpUpdateItem(userID uint, in updateItemInput) (itemSummary, error) {
	item, ok := h.findOwnedItem(userID, in.ID)
	if !ok {
		return itemSummary{}, fmt.Errorf("item %d not found", in.ID)
	}
	if in.Title != nil {
		item.Title = strings.TrimSpace(*in.Title)
	}
	if in.Username != nil {
		item.Username = *in.Username
	}
	if in.URL != nil {
		item.URL = *in.URL
	}
	if in.Notes != nil {
		item.Notes = *in.Notes
	}
	if in.Category != nil && strings.TrimSpace(*in.Category) != "" {
		item.Category = strings.TrimSpace(*in.Category)
	}
	if in.Favorite != nil {
		item.Favorite = *in.Favorite
	}
	if in.Password != nil && *in.Password != "" {
		dek, err := h.userDEK(userID)
		if err != nil {
			return itemSummary{}, fmt.Errorf("failed to load encryption key")
		}
		cipherPwd, err := crypto.Encrypt(dek, []byte(*in.Password))
		if err != nil {
			return itemSummary{}, fmt.Errorf("failed to encrypt password")
		}
		item.CipherPassword = cipherPwd
	}
	if in.TOTP != nil {
		if trimmed := strings.TrimSpace(*in.TOTP); trimmed == "" {
			item.CipherTOTP = ""
		} else {
			dek, err := h.userDEK(userID)
			if err != nil {
				return itemSummary{}, fmt.Errorf("failed to load encryption key")
			}
			cipherTotp, err := crypto.Encrypt(dek, []byte(trimmed))
			if err != nil {
				return itemSummary{}, fmt.Errorf("failed to encrypt totp")
			}
			item.CipherTOTP = cipherTotp
		}
	}
	if in.Extra != nil {
		dek, err := h.userDEK(userID)
		if err != nil {
			return itemSummary{}, fmt.Errorf("failed to load encryption key")
		}
		cipherExtra, err := encryptExtraJSON(dek, in.Extra)
		if err != nil {
			return itemSummary{}, fmt.Errorf("failed to encrypt extra fields")
		}
		item.CipherExtra = cipherExtra
	}
	if err := h.DB.Save(&item).Error; err != nil {
		return itemSummary{}, fmt.Errorf("failed to update item")
	}
	return summarize(item), nil
}

// mcpSaveCredential creates or updates an item matched by title (case-insensitive).
func (h *Handler) mcpSaveCredential(userID uint, in saveCredentialInput) (map[string]any, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("title is required")
	}

	var existing models.VaultItem
	err := h.DB.Where("user_id = ? AND LOWER(title) = ?", userID, strings.ToLower(title)).First(&existing).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		item, cerr := h.mcpCreateItem(userID, createItemInput{
			Title:    title,
			Username: in.Username,
			Password: in.Password,
			TOTP:     in.TOTP,
			Extra:    in.Extra,
			URL:      in.URL,
			Notes:    in.Notes,
			Category: in.Category,
		})
		if cerr != nil {
			return nil, cerr
		}
		return map[string]any{"created": true, "item": item}, nil
	}
	if err != nil {
		return nil, err
	}

	upd := updateItemInput{ID: existing.ID}
	if in.Username != "" {
		upd.Username = &in.Username
	}
	if in.Password != "" {
		upd.Password = &in.Password
	}
	if in.TOTP != "" {
		upd.TOTP = &in.TOTP
	}
	if len(in.Extra) > 0 {
		upd.Extra = in.Extra
	}
	if in.URL != "" {
		upd.URL = &in.URL
	}
	if in.Notes != "" {
		upd.Notes = &in.Notes
	}
	if in.Category != "" {
		upd.Category = &in.Category
	}

	item, err := h.mcpUpdateItem(userID, upd)
	if err != nil {
		return nil, err
	}
	return map[string]any{"created": false, "item": item}, nil
}

func (h *Handler) mcpDeleteItem(userID, id uint) error {
	res := h.DB.Where("id = ? AND user_id = ?", id, userID).Delete(&models.VaultItem{})
	if res.Error != nil {
		return fmt.Errorf("failed to delete item")
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("item %d not found", id)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Password generation
// ---------------------------------------------------------------------------

func generateRandomPassword(in generatePasswordInput) (string, error) {
	length := in.Length
	if length == 0 {
		length = 20
	}
	if length < 6 || length > 128 {
		return "", fmt.Errorf("length must be between 6 and 128")
	}

	boolOr := func(p *bool) bool {
		if p == nil {
			return true
		}
		return *p
	}

	sets := make([]string, 0, 4)
	if boolOr(in.Lower) {
		sets = append(sets, "abcdefghijklmnopqrstuvwxyz")
	}
	if boolOr(in.Upper) {
		sets = append(sets, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	}
	if boolOr(in.Digits) {
		sets = append(sets, "0123456789")
	}
	if boolOr(in.Symbols) {
		sets = append(sets, "!@#$%^&*()-_=+[]{};:,.?/")
	}
	if len(sets) == 0 {
		sets = append(sets, "abcdefghijklmnopqrstuvwxyz")
	}

	pool := strings.Join(sets, "")
	chars := make([]byte, 0, length)
	randChar := func(set string) (byte, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			return 0, err
		}
		return set[n.Int64()], nil
	}

	for _, set := range sets {
		c, err := randChar(set)
		if err != nil {
			return "", err
		}
		chars = append(chars, c)
	}
	for len(chars) < length {
		c, err := randChar(pool)
		if err != nil {
			return "", err
		}
		chars = append(chars, c)
	}
	// Fisher-Yates shuffle
	for i := len(chars) - 1; i > 0; i-- {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		chars[i], chars[j.Int64()] = chars[j.Int64()], chars[i]
	}
	return string(chars), nil
}

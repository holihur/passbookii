package handlers

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"passbookii/crypto"
	"passbookii/models"
)

// exportItem is the portable, plaintext representation used for import/export.
type exportItem struct {
	Title    string            `json:"title"`
	Username string            `json:"username,omitempty"`
	Password string            `json:"password,omitempty"`
	TOTP     string            `json:"totp,omitempty"`
	URL      string            `json:"url,omitempty"`
	Notes    string            `json:"notes,omitempty"`
	Category string            `json:"category,omitempty"`
	Favorite bool              `json:"favorite"`
	Extra    map[string]string `json:"extra,omitempty"`
}

type exportFile struct {
	Application string       `json:"application"`
	Version     int          `json:"version"`
	ExportedAt  string       `json:"exported_at"`
	Count       int          `json:"count"`
	Items       []exportItem `json:"items"`
}

type transferRequest struct {
	Format     string `json:"format"`
	Passphrase string `json:"passphrase"`
	Content    string `json:"content"`
}

// loadExportItems decrypts every item of the user into the portable form.
func (h *Handler) loadExportItems(userID uint) ([]exportItem, error) {
	dek, err := h.userDEK(userID)
	if err != nil {
		return nil, err
	}
	var rows []models.VaultItem
	if err := h.DB.Where("user_id = ?", userID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]exportItem, 0, len(rows))
	for _, r := range rows {
		v := toView(r, dek)
		items = append(items, exportItem{
			Title:    v.Title,
			Username: v.Username,
			Password: v.Password,
			TOTP:     v.TOTP,
			URL:      v.URL,
			Notes:    v.Notes,
			Category: v.Category,
			Favorite: v.Favorite,
			Extra:    v.Extra,
		})
	}
	return items, nil
}

// Export returns the whole vault as JSON, CSV or a passphrase-encrypted backup.
func (h *Handler) Export(c *gin.Context) {
	var req transferRequest
	_ = c.ShouldBindJSON(&req)

	userID := c.GetUint("userID")
	items, err := h.loadExportItems(userID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	switch strings.ToLower(strings.TrimSpace(req.Format)) {
	case "csv":
		content, err := itemsToCSV(items)
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"filename": "passbookii.csv", "mime": "text/csv", "count": len(items), "content": content})

	case "encrypted":
		if len(req.Passphrase) < 8 {
			abort(c, http.StatusBadRequest, CodePassphraseTooShort)
			return
		}
		plain, err := json.Marshal(exportFile{
			Application: "passbookii",
			Version:     1,
			ExportedAt:  time.Now().UTC().Format(time.RFC3339),
			Count:       len(items),
			Items:       items,
		})
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		enc, err := crypto.EncryptWithPassphrase(req.Passphrase, plain)
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"filename": "passbookii.backup.json", "mime": "application/octet-stream", "count": len(items), "content": enc})

	default:
		plain, err := json.MarshalIndent(exportFile{
			Application: "passbookii",
			Version:     1,
			ExportedAt:  time.Now().UTC().Format(time.RFC3339),
			Count:       len(items),
			Items:       items,
		}, "", "  ")
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"filename": "passbookii.json", "mime": "application/json", "count": len(items), "content": string(plain)})
	}
}

// Sentinel parse errors, mapped to codes before they reach the client.
var (
	errEmptyContent     = errors.New("empty content")
	errUnrecognizedJSON = errors.New("unrecognized json")
	errItemsMissing     = errors.New("items array missing")
	errInvalidCSV       = errors.New("invalid csv")
)

func transferErrorCode(err error) string {
	switch {
	case errors.Is(err, errEmptyContent):
		return CodeEmptyContent
	case errors.Is(err, errUnrecognizedJSON):
		return CodeUnrecognizedJSON
	case errors.Is(err, errItemsMissing):
		return CodeItemsMissing
	case errors.Is(err, errInvalidCSV):
		return CodeInvalidCSV
	default:
		return CodeInvalidRequest
	}
}

// Import accepts JSON, CSV or an encrypted backup and adds the entries.
func (h *Handler) Import(c *gin.Context) {
	var req transferRequest
	if !bindJSON(c, &req) {
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		abort(c, http.StatusBadRequest, CodeContentRequired)
		return
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "" || format == "auto" {
		t := strings.TrimSpace(req.Content)
		if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			format = "json"
		} else {
			format = "csv"
		}
	}

	var (
		items []exportItem
		err   error
	)
	switch format {
	case "encrypted":
		if req.Passphrase == "" {
			abort(c, http.StatusBadRequest, CodePassphraseRequired)
			return
		}
		var decrypted []byte
		decrypted, err = crypto.DecryptWithPassphrase(req.Passphrase, strings.TrimSpace(req.Content))
		if err != nil {
			abort(c, http.StatusBadRequest, CodeDecryptFailed)
			return
		}
		items, err = parseImportedJSON(decrypted)
	case "csv":
		items, err = parseImportedCSV(req.Content)
	default:
		items, err = parseImportedJSON([]byte(req.Content))
	}
	if err != nil {
		abort(c, http.StatusBadRequest, transferErrorCode(err))
		return
	}

	created, err := h.importItems(c.GetUint("userID"), items)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"imported": created, "total": len(items)})
}

// importItems encrypts and inserts the given entries for a user.
func (h *Handler) importItems(userID uint, items []exportItem) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	dek, err := h.userDEK(userID)
	if err != nil {
		return 0, err
	}

	toCreate := make([]models.VaultItem, 0, len(items))
	for _, it := range items {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		cipherPwd, err := crypto.Encrypt(dek, []byte(it.Password))
		if err != nil {
			return 0, err
		}
		category := strings.TrimSpace(it.Category)
		if category == "" {
			category = "uncategorized"
		}
		row := models.VaultItem{
			UserID:         userID,
			Title:          title,
			Username:       it.Username,
			URL:            it.URL,
			Notes:          it.Notes,
			Category:       category,
			Favorite:       it.Favorite,
			CipherPassword: cipherPwd,
		}
		if trimmed := strings.TrimSpace(it.TOTP); trimmed != "" {
			enc, err := crypto.Encrypt(dek, []byte(trimmed))
			if err != nil {
				return 0, err
			}
			row.CipherTOTP = enc
		}
		if len(it.Extra) > 0 {
			enc, err := encryptExtraJSON(dek, it.Extra)
			if err != nil {
				return 0, err
			}
			row.CipherExtra = enc
		}
		toCreate = append(toCreate, row)
	}
	if len(toCreate) == 0 {
		return 0, nil
	}
	if err := h.DB.CreateInBatches(&toCreate, 100).Error; err != nil {
		return 0, err
	}
	return len(toCreate), nil
}

// ---------------------------------------------------------------------------
// CSV
// ---------------------------------------------------------------------------

// itemsToCSV writes the Bitwarden-style column layout, plus an `extra` JSON
// column so a Passbookii round-trip is lossless.
func itemsToCSV(items []exportItem) (string, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{"folder", "name", "username", "password", "url", "notes", "totp", "extra"}
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, it := range items {
		extra := ""
		if len(it.Extra) > 0 {
			b, err := json.Marshal(it.Extra)
			if err != nil {
				return "", err
			}
			extra = string(b)
		}
		row := []string{
			csvSafe(it.Category), csvSafe(it.Title), csvSafe(it.Username),
			csvSafe(it.Password), csvSafe(it.URL), csvSafe(it.Notes),
			csvSafe(it.TOTP), extra,
		}
		if err := w.Write(row); err != nil {
			return "", err
		}
	}
	w.Flush()
	return buf.String(), w.Error()
}

func normalizeHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(" ", "", "_", "", "-", "", ".", "").Replace(s)
	return s
}

// csvSafe neutralises spreadsheet formula injection by prefixing cells that
// start with a formula trigger. csvUnsafe reverses it on import, so a
// Passbookii round-trip stays lossless.
func csvSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

func csvUnsafe(s string) string {
	if len(s) >= 2 && s[0] == '\'' {
		switch s[1] {
		case '=', '+', '-', '@', '\t', '\r':
			return s[1:]
		}
	}
	return s
}

func parseImportedCSV(content string) ([]exportItem, error) {
	r := csv.NewReader(strings.NewReader(content))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, errInvalidCSV
	}
	if len(rows) == 0 {
		return nil, errEmptyContent
	}

	header := rows[0]
	cols := make([]string, len(header))
	for i, h := range header {
		cols[i] = normalizeHeader(h)
	}
	idx := func(names ...string) int {
		for i, c := range cols {
			for _, n := range names {
				if c == n {
					return i
				}
			}
		}
		return -1
	}

	titleI := idx("name", "title", "account")
	userI := idx("username", "login", "user", "email")
	passI := idx("password", "pass")
	urlI := idx("url", "uri", "website", "loginuri")
	notesI := idx("notes", "note", "comment")
	totpI := idx("totp", "otp", "otpauth")
	catI := idx("folder", "category", "group")
	extraI := idx("extra")

	known := map[int]bool{}
	for _, i := range []int{titleI, userI, passI, urlI, notesI, totpI, catI, extraI} {
		if i >= 0 {
			known[i] = true
		}
	}
	cell := func(row []string, i int) string {
		if i >= 0 && i < len(row) {
			return csvUnsafe(row[i])
		}
		return ""
	}

	out := make([]exportItem, 0, len(rows)-1)
	for _, row := range rows[1:] {
		it := exportItem{
			Title:    cell(row, titleI),
			Username: cell(row, userI),
			Password: cell(row, passI),
			URL:      cell(row, urlI),
			Notes:    cell(row, notesI),
			TOTP:     cell(row, totpI),
			Category: cell(row, catI),
		}
		if e := cell(row, extraI); e != "" {
			m := map[string]string{}
			if json.Unmarshal([]byte(e), &m) == nil {
				it.Extra = m
			}
		}
		// Keep any unrecognised non-empty columns as custom fields.
		for i, c := range cols {
			if known[i] || c == "" || i >= len(row) || row[i] == "" {
				continue
			}
			if it.Extra == nil {
				it.Extra = map[string]string{}
			}
			it.Extra[header[i]] = csvUnsafe(row[i])
		}
		if strings.TrimSpace(it.Title) != "" {
			out = append(out, it)
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// JSON (Passbookii, Bitwarden and bare arrays)
// ---------------------------------------------------------------------------

func parseImportedJSON(data []byte) ([]exportItem, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, errEmptyContent
	}

	if data[0] == '[' {
		return decodeRawItems(data)
	}
	if data[0] != '{' {
		return nil, errUnrecognizedJSON
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, errUnrecognizedJSON
	}
	raw, ok := obj["items"]
	if !ok {
		return nil, errItemsMissing
	}
	return decodeRawItems(raw)
}

func decodeRawItems(raw []byte) ([]exportItem, error) {
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, errItemsMissing
	}
	out := make([]exportItem, 0, len(arr))
	for _, m := range arr {
		if it := mapJSONItem(m); strings.TrimSpace(it.Title) != "" {
			out = append(out, it)
		}
	}
	return out, nil
}

func mapJSONItem(m map[string]any) exportItem {
	getStr := func(src map[string]any, keys ...string) string {
		for _, k := range keys {
			if v, ok := src[k]; ok {
				if s, ok := v.(string); ok && s != "" {
					return s
				}
			}
		}
		return ""
	}

	it := exportItem{
		Title:    getStr(m, "title", "name", "account"),
		Username: getStr(m, "username", "user"),
		Password: getStr(m, "password", "pass"),
		TOTP:     getStr(m, "totp", "otp"),
		URL:      getStr(m, "url", "uri", "website"),
		Notes:    getStr(m, "notes", "note"),
		Category: getStr(m, "category", "folder", "group"),
	}
	if v, ok := m["favorite"].(bool); ok {
		it.Favorite = v
	}

	// Bitwarden nests credentials under "login".
	if login, ok := m["login"].(map[string]any); ok {
		if it.Username == "" {
			it.Username = getStr(login, "username", "user")
		}
		if it.Password == "" {
			it.Password = getStr(login, "password")
		}
		if it.TOTP == "" {
			it.TOTP = getStr(login, "totp")
		}
		if it.URL == "" {
			if uris, ok := login["uris"].([]any); ok && len(uris) > 0 {
				if u, ok := uris[0].(map[string]any); ok {
					it.URL = getStr(u, "uri", "url")
				}
			}
		}
	}

	// Passbookii "extra" object.
	if em, ok := m["extra"].(map[string]any); ok {
		for k, v := range em {
			if s, ok := v.(string); ok {
				if it.Extra == nil {
					it.Extra = map[string]string{}
				}
				it.Extra[k] = s
			}
		}
	}
	// Bitwarden "fields" array of custom fields.
	if fields, ok := m["fields"].([]any); ok {
		for _, f := range fields {
			fm, ok := f.(map[string]any)
			if !ok {
				continue
			}
			name := getStr(fm, "name")
			if name == "" {
				continue
			}
			if it.Extra == nil {
				it.Extra = map[string]string{}
			}
			it.Extra[name] = getStr(fm, "value")
		}
	}

	return it
}

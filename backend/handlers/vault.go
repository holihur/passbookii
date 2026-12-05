package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"passbookii/crypto"
	"passbookii/models"
)

// encryptExtraJSON marshals and encrypts a map of additional fields.
func encryptExtraJSON(dek []byte, m map[string]string) (string, error) {
	if len(m) == 0 {
		return "", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return crypto.Encrypt(dek, b)
}

// decryptExtraJSON reverses encryptExtraJSON, returning an empty map on
// missing or corrupt data so the API always returns an object.
func decryptExtraJSON(dek []byte, encoded string) map[string]string {
	if encoded == "" {
		return map[string]string{}
	}
	b, err := crypto.Decrypt(dek, encoded)
	if err != nil {
		return map[string]string{}
	}
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]string{}
	}
	return m
}

// userDEK loads and unwraps the data-encryption key for a user.
func (h *Handler) userDEK(userID uint) ([]byte, error) {
	var user models.User
	if err := h.DB.Select("id", "wrapped_dek").First(&user, userID).Error; err != nil {
		return nil, err
	}
	return crypto.UnwrapKey(h.MasterKey, user.WrappedDEK)
}

type itemView struct {
	models.VaultItem
	Password string            `json:"password"`
	TOTP     string            `json:"totp"`
	Extra    map[string]string `json:"extra"`
}

func toView(item models.VaultItem, dek []byte) itemView {
	password := ""
	if item.CipherPassword != "" {
		if plain, err := crypto.Decrypt(dek, item.CipherPassword); err == nil {
			password = string(plain)
		}
	}
	totp := ""
	if item.CipherTOTP != "" {
		if plain, err := crypto.Decrypt(dek, item.CipherTOTP); err == nil {
			totp = string(plain)
		}
	}
	return itemView{
		VaultItem: item,
		Password:  password,
		TOTP:      totp,
		Extra:     decryptExtraJSON(dek, item.CipherExtra),
	}
}

// ListItems returns all vault items for the authenticated user.
func (h *Handler) ListItems(c *gin.Context) {
	userID := c.GetUint("userID")
	dek, err := h.userDEK(userID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	var items []models.VaultItem
	q := h.DB.Where("user_id = ?", userID).Order("favorite desc, updated_at desc")

	if search := strings.TrimSpace(c.Query("q")); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		q = q.Where("LOWER(title) LIKE ? OR LOWER(username) LIKE ? OR LOWER(url) LIKE ?", like, like, like)
	}
	if cat := strings.TrimSpace(c.Query("category")); cat != "" {
		q = q.Where("category = ?", cat)
	}
	if c.Query("favorite") == "true" {
		q = q.Where("favorite = ?", true)
	}

	if err := q.Find(&items).Error; err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	views := make([]itemView, 0, len(items))
	for _, it := range items {
		views = append(views, toView(it, dek))
	}
	c.JSON(http.StatusOK, gin.H{"items": views})
}

type itemRequest struct {
	Title    string             `json:"title" binding:"required"`
	Username string             `json:"username"`
	Password string             `json:"password"`
	TOTP     *string            `json:"totp"`
	Extra    *map[string]string `json:"extra"`
	URL      string             `json:"url"`
	Notes    string             `json:"notes"`
	Category string             `json:"category"`
	Favorite *bool              `json:"favorite"`
}

// CreateItem stores a new credential.
func (h *Handler) CreateItem(c *gin.Context) {
	userID := c.GetUint("userID")
	var req itemRequest
	if !bindJSON(c, &req) {
		return
	}

	dek, err := h.userDEK(userID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	cipherPwd, err := crypto.Encrypt(dek, []byte(req.Password))
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	item := models.VaultItem{
		UserID:         userID,
		Title:          strings.TrimSpace(req.Title),
		Username:       req.Username,
		URL:            req.URL,
		Notes:          req.Notes,
		Category:       strings.TrimSpace(req.Category),
		CipherPassword: cipherPwd,
	}
	if req.TOTP != nil {
		if trimmed := strings.TrimSpace(*req.TOTP); trimmed != "" {
			cipherTotp, err := crypto.Encrypt(dek, []byte(trimmed))
			if err != nil {
				abort(c, http.StatusInternalServerError, CodeInternalError)
				return
			}
			item.CipherTOTP = cipherTotp
		}
	}
	if req.Extra != nil {
		cipherExtra, err := encryptExtraJSON(dek, *req.Extra)
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		item.CipherExtra = cipherExtra
	}
	if req.Favorite != nil {
		item.Favorite = *req.Favorite
	}
	if item.Category == "" {
		item.Category = "uncategorized"
	}

	if err := h.DB.Create(&item).Error; err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"item": toView(item, dek)})
}

// findOwnedItem fetches an item ensuring it belongs to the user.
func (h *Handler) findOwnedItem(userID, id uint) (models.VaultItem, bool) {
	var item models.VaultItem
	if err := h.DB.Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		return item, false
	}
	return item, true
}

// UpdateItem modifies an existing credential.
func (h *Handler) UpdateItem(c *gin.Context) {
	userID := c.GetUint("userID")
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		abort(c, http.StatusBadRequest, CodeInvalidID)
		return
	}

	item, ok := h.findOwnedItem(userID, uint(id))
	if !ok {
		abort(c, http.StatusNotFound, CodeItemNotFound)
		return
	}

	var req itemRequest
	if !bindJSON(c, &req) {
		return
	}

	dek, err := h.userDEK(userID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	item.Title = strings.TrimSpace(req.Title)
	item.Username = req.Username
	item.URL = req.URL
	item.Notes = req.Notes
	if strings.TrimSpace(req.Category) != "" {
		item.Category = strings.TrimSpace(req.Category)
	}
	if req.Favorite != nil {
		item.Favorite = *req.Favorite
	}
	if req.Password != "" {
		cipherPwd, err := crypto.Encrypt(dek, []byte(req.Password))
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		item.CipherPassword = cipherPwd
	}
	if req.TOTP != nil {
		trimmed := strings.TrimSpace(*req.TOTP)
		if trimmed == "" {
			item.CipherTOTP = "" // explicit clear
		} else {
			cipherTotp, err := crypto.Encrypt(dek, []byte(trimmed))
			if err != nil {
				abort(c, http.StatusInternalServerError, CodeInternalError)
				return
			}
			item.CipherTOTP = cipherTotp
		}
	}
	if req.Extra != nil {
		cipherExtra, err := encryptExtraJSON(dek, *req.Extra)
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		item.CipherExtra = cipherExtra
	}

	if err := h.DB.Save(&item).Error; err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"item": toView(item, dek)})
}

// DeleteItem removes a credential.
func (h *Handler) DeleteItem(c *gin.Context) {
	userID := c.GetUint("userID")
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		abort(c, http.StatusBadRequest, CodeInvalidID)
		return
	}

	res := h.DB.Where("id = ? AND user_id = ?", uint(id), userID).Delete(&models.VaultItem{})
	if res.Error != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	if res.RowsAffected == 0 {
		abort(c, http.StatusNotFound, CodeItemNotFound)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

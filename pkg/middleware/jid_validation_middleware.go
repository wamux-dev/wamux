package auth_middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	applog "github.com/wamux-dev/wamux/pkg/applog"
	"github.com/wamux-dev/wamux/pkg/utils"
)

// JIDValidationMiddleware validates JID parameters in request bodies
type JIDValidationMiddleware struct{}

// maxBodyBytes caps how much of a JSON request body the validation middleware
// buffers in memory. These bodies are small (a JID plus a caption at most); the
// limit keeps a large upload from being fully buffered before the handler even
// sees it. 4 MiB is comfortably above the biggest legitimate JSON payload
// (base64 media goes through the URL field or multipart, not this path).
const maxBodyBytes = 4 << 20

// readBody reads the (bounded) JSON body and restores it for downstream
// handlers. It returns false and writes a 413 when the body is too large.
func readBody(c *gin.Context) ([]byte, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if _, ok := err.(*http.MaxBytesError); ok {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("request body exceeds %d bytes", maxBodyBytes)})
			c.Abort()
			return nil, false
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read request body"})
		c.Abort()
		return nil, false
	}
	// Restore the request body for downstream handlers
	c.Request.Body = io.NopCloser(bytes.NewBuffer(body))
	return body, true
}

// NewJIDValidationMiddleware creates a new JID validation middleware
func NewJIDValidationMiddleware() *JIDValidationMiddleware {
	return &JIDValidationMiddleware{}
}

// abortError writes the JSON error response and stops the chain.
func abortError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
	c.Abort()
}

// restoreBody lets a middleware hand an already-read prefix back to the
// downstream handler together with the unread remainder.
type restoreBody struct {
	io.Reader
	io.Closer
}

// readBodyAllowLarge is the upload-route counterpart of readBody. JSON uploads
// (base64 media in /send/media, /send/album, /send/async/media) can legitimately
// exceed maxBodyBytes, but they are capped by uploadGuard at MAX_UPLOAD_BYTES.
// When the body is larger than maxBodyBytes it is restored untouched and skip is
// true so the handler can stream/decode it without this middleware buffering it.
func readBodyAllowLarge(c *gin.Context) (body []byte, skip bool, ok bool) {
	if c.Request.ContentLength > maxBodyBytes {
		return nil, true, true
	}

	original := c.Request.Body
	data, err := io.ReadAll(io.LimitReader(original, maxBodyBytes+1))
	if err != nil {
		if _, isMax := err.(*http.MaxBytesError); isMax {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("request body exceeds %d bytes", maxBodyBytes)})
			c.Abort()
			return nil, false, false
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read request body"})
		c.Abort()
		return nil, false, false
	}
	if len(data) > maxBodyBytes {
		// Replay the consumed prefix with the unread body. The outer
		// MaxBytesReader still enforces the route's real upload limit.
		c.Request.Body = &restoreBody{
			Reader: io.MultiReader(bytes.NewReader(data), original),
			Closer: original,
		}
		return nil, true, true
	}

	c.Request.Body = io.NopCloser(bytes.NewReader(data))
	return data, false, true
}

// parseJSONRequest gates on content type, reads the bounded body and
// unmarshals it. Non-JSON requests pass through with c.Next(); multipart
// requests go to onMultipart when given. It returns ok=false when the handler
// must return (already passed through, handled as multipart, or aborted).
func parseJSONRequest(c *gin.Context, onMultipart func()) (map[string]interface{}, bool) {
	contentType := c.ContentType()
	if !strings.Contains(contentType, "application/json") {
		if onMultipart != nil && strings.Contains(contentType, "multipart/form-data") {
			onMultipart()
			return nil, false
		}
		c.Next()
		return nil, false
	}
	body, ok := readBody(c)
	if !ok {
		return nil, false
	}
	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		abortError(c, http.StatusBadRequest, "Invalid JSON format")
		return nil, false
	}
	return data, true
}

// finishJSON rewrites the body when a validator normalized a value, then
// continues the chain. A marshal failure aborts with a 500.
func finishJSON(c *gin.Context, data map[string]interface{}, modified bool) {
	if modified {
		newBody, err := json.Marshal(data)
		if err != nil {
			abortError(c, http.StatusInternalServerError, "Failed to process request")
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewBuffer(newBody))
	}
	c.Next()
}

// validateJIDString validates one value with utils.CreateJID, writing a 400
// labelled with label on failure. The returned string is the normalized JID.
func validateJIDString(c *gin.Context, label, value string) (string, bool) {
	normalized, err := utils.CreateJID(value)
	if err != nil {
		abortError(c, http.StatusBadRequest, fmt.Sprintf("Invalid %s format: %s", label, err.Error()))
		return "", false
	}
	return normalized, true
}

// ValidateJIDFields validates and normalizes JID fields in request body
func (m *JIDValidationMiddleware) ValidateJIDFields(fieldNames ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		data, ok := parseJSONRequest(c, func() { m.validateFormFields(c, fieldNames...) })
		if !ok {
			return
		}

		modified := false
		for _, fieldName := range fieldNames {
			value, exists := data[fieldName]
			if !exists {
				continue
			}
			strValue, isStr := value.(string)
			if !isStr || strValue == "" {
				abortError(c, http.StatusBadRequest, fmt.Sprintf("%s is required and cannot be empty", fieldName))
				return
			}
			normalizedJID, valid := validateJIDString(c, fieldName, strValue)
			if !valid {
				return
			}
			if normalizedJID != strValue {
				data[fieldName] = normalizedJID
				modified = true
				applog.Logger.LogDebug("Normalized %s from %s to %s", fieldName, strValue, normalizedJID)
			}
		}

		finishJSON(c, data, modified)
	}
}

// validateFormFields validates JID fields in multipart form data
func (m *JIDValidationMiddleware) validateFormFields(c *gin.Context, fieldNames ...string) {
	for _, fieldName := range fieldNames {
		value := c.PostForm(fieldName)
		if value != "" {
			if _, valid := validateJIDString(c, fieldName, value); !valid {
				return
			}
		} else if fieldName == "number" { // number is typically required
			abortError(c, http.StatusBadRequest, fmt.Sprintf("%s is required and cannot be empty", fieldName))
			return
		}
	}
	c.Next()
}

// validateNumberValue validates the "number" field (single string or array of
// strings) shared by ValidateNumberField and ValidateNumberFieldWithFormatJid.
// Emptiness and type errors are always reported; format validation and
// normalization only run when formatJid is true. It returns ok=false when a
// response was written and the handler must return.
func validateNumberValue(c *gin.Context, data map[string]interface{}, formatJid bool) (modified bool, ok bool) {
	value, exists := data["number"]
	if !exists {
		return false, true
	}

	if arrayValue, isArray := value.([]interface{}); isArray {
		if len(arrayValue) == 0 {
			abortError(c, http.StatusBadRequest, "number array cannot be empty")
			return false, false
		}
		for i, item := range arrayValue {
			strValue, isStr := item.(string)
			if !isStr || strValue == "" {
				abortError(c, http.StatusBadRequest, fmt.Sprintf("number[%d] cannot be empty", i))
				return false, false
			}
			if !formatJid {
				continue
			}
			normalizedJID, valid := validateJIDString(c, fmt.Sprintf("number[%d]", i), strValue)
			if !valid {
				return false, false
			}
			if normalizedJID != strValue {
				arrayValue[i] = normalizedJID
				modified = true
				applog.Logger.LogDebug("Normalized number[%d] from %s to %s", i, strValue, normalizedJID)
			}
		}
		return modified, true
	}

	strValue, isStr := value.(string)
	if !isStr {
		abortError(c, http.StatusBadRequest, "number must be a string or array of strings")
		return false, false
	}
	if strValue == "" {
		abortError(c, http.StatusBadRequest, "number is required and cannot be empty")
		return false, false
	}
	if !formatJid {
		return modified, true
	}
	normalizedJID, valid := validateJIDString(c, "number", strValue)
	if !valid {
		return false, false
	}
	if normalizedJID != strValue {
		data["number"] = normalizedJID
		modified = true
		applog.Logger.LogDebug("Normalized number from %s to %s", strValue, normalizedJID)
	}
	return modified, true
}

// ValidateNumberField is a convenience method for the common "number" field
// It handles both single strings and arrays of strings
func (m *JIDValidationMiddleware) ValidateNumberField() gin.HandlerFunc {
	return func(c *gin.Context) {
		data, ok := parseJSONRequest(c, func() { m.validateFormFields(c, "number") })
		if !ok {
			return
		}
		modified, valid := validateNumberValue(c, data, true)
		if !valid {
			return
		}
		finishJSON(c, data, modified)
	}
}

// ValidateMultipleNumbers validates multiple number fields (for arrays or multiple contacts)
func (m *JIDValidationMiddleware) ValidateMultipleNumbers(fieldName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		data, ok := parseJSONRequest(c, nil)
		if !ok {
			return
		}

		modified := false
		if value, exists := data[fieldName]; exists {
			if arrayValue, isArray := value.([]interface{}); isArray {
				for i, item := range arrayValue {
					strValue, isStr := item.(string)
					if !isStr || strValue == "" {
						continue
					}
					normalizedJID, valid := validateJIDString(c, fmt.Sprintf("%s[%d]", fieldName, i), strValue)
					if !valid {
						return
					}
					if normalizedJID != strValue {
						arrayValue[i] = normalizedJID
						modified = true
					}
				}
			}
		}

		finishJSON(c, data, modified)
	}
}

// ValidateNumberFieldWithFormatJid validates number field but respects FormatJid parameter
// When FormatJid is true (default), numbers are normalized to full JID format
// When FormatJid is false, numbers are kept as received (raw format)
func (m *JIDValidationMiddleware) ValidateNumberFieldWithFormatJid() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.Contains(c.ContentType(), "application/json") {
			c.Next()
			return
		}

		body, skip, ok := readBodyAllowLarge(c)
		if !ok {
			return
		}
		if skip {
			// Large JSON media uploads are validated by their handlers and
			// capped by uploadGuard at MAX_UPLOAD_BYTES.
			c.Next()
			return
		}

		var data map[string]interface{}
		if err := json.Unmarshal(body, &data); err != nil {
			abortError(c, http.StatusBadRequest, "Invalid JSON format")
			return
		}

		// Check FormatJid parameter (default is true)
		formatJid := true
		if formatJidValue, exists := data["formatJid"]; exists {
			if formatJidBool, isBool := formatJidValue.(bool); isBool {
				formatJid = formatJidBool
			}
		}

		modified, valid := validateNumberValue(c, data, formatJid)
		if !valid {
			return
		}
		finishJSON(c, data, modified)
	}
}

// ValidateContactFields validates contact-specific fields that may contain phone numbers
func (m *JIDValidationMiddleware) ValidateContactFields() gin.HandlerFunc {
	return func(c *gin.Context) {
		data, ok := parseJSONRequest(c, nil)
		if !ok {
			return
		}

		modified := false

		// Validate main number field
		if value, exists := data["number"]; exists {
			if strValue, isStr := value.(string); isStr && strValue != "" {
				normalizedJID, valid := validateJIDString(c, "number", strValue)
				if !valid {
					return
				}
				if normalizedJID != strValue {
					data["number"] = normalizedJID
					modified = true
				}
			}
		}

		// Validate vcard phone field if present
		if vcardMap, isMap := data["vcard"].(map[string]interface{}); isMap {
			if phoneStr, isStr := vcardMap["phone"].(string); isStr && phoneStr != "" {
				// For vcard phone, we just validate format but don't necessarily convert to JID
				if _, valid := validateJIDString(c, "vcard phone", phoneStr); !valid {
					return
				}
			}
		}

		// Validate each contacts[] phone the same way when present.
		if arr, isArr := data["contacts"].([]interface{}); isArr {
			for _, item := range arr {
				itemMap, isMap := item.(map[string]interface{})
				if !isMap {
					continue
				}
				if phoneStr, isStr := itemMap["phone"].(string); isStr && phoneStr != "" {
					if _, valid := validateJIDString(c, "contacts phone", phoneStr); !valid {
						return
					}
				}
			}
		}

		finishJSON(c, data, modified)
	}
}

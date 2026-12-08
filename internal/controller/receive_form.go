package controller

import (
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"
)

// postGetFull retrieves a POST parameter. For urlencoded forms it reads the
// full raw body itself instead of relying on net/http's bounded ParseForm,
// which truncates a form at 10 MB. Chapter payloads can legitimately be larger.
func postGetFull(r *ghttp.Request, key string) string {
	// Custom and query parameters do not require consuming the request body.
	if val := r.GetParam(key).String(); val != "" {
		return val
	}
	if val := r.GetQuery(key).String(); val != "" {
		return val
	}
	if r.Request == nil {
		return ""
	}

	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "multipart/") {
		// maxMemory controls memory spooling, not total request size.
		_ = r.Request.ParseMultipartForm(32 << 20)
		if r.Request.PostForm != nil {
			if vals, ok := r.Request.PostForm[key]; ok && len(vals) > 0 {
				return vals[0]
			}
		}
		if r.Request.MultipartForm != nil && r.Request.MultipartForm.Value != nil {
			if vals, ok := r.Request.MultipartForm.Value[key]; ok && len(vals) > 0 {
				return vals[0]
			}
		}
		return ""
	}

	if body := r.GetBody(); len(body) > 0 {
		if values, _ := url.ParseQuery(string(body)); values != nil {
			if vals, ok := values[key]; ok {
				if len(vals) > 0 {
					return vals[0]
				}
				return ""
			}
		}
	}
	// Fall back to raw net/http PostForm for simple fields when raw body
	// parsing did not find the key, preserving PHP-style array-name tolerance.
	if r.Request.PostForm != nil {
		if vals, ok := r.Request.PostForm[key]; ok && len(vals) > 0 {
			return vals[0]
		}
	}
	return ""
}

// receiveFormValues returns all submitted form fields without net/http's 10 MB
// urlencoded form cap. Values parsed from the full raw body take precedence
// over any already-populated (possibly truncated) PostForm.
func receiveFormValues(r *ghttp.Request) map[string][]string {
	values := make(map[string][]string)
	if r.Request == nil {
		return values
	}

	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "multipart/") {
		_ = r.Request.ParseMultipartForm(32 << 20) // memory spooling only
		if r.Request.PostForm != nil {
			for key, vals := range r.Request.PostForm {
				values[key] = append([]string(nil), vals...)
			}
		}
		if r.Request.MultipartForm != nil && r.Request.MultipartForm.Value != nil {
			for key, vals := range r.Request.MultipartForm.Value {
				if _, exists := values[key]; exists {
					continue
				}
				values[key] = append([]string(nil), vals...)
			}
		}
		return values
	}

	if r.Request.PostForm != nil {
		for key, vals := range r.Request.PostForm {
			values[key] = append([]string(nil), vals...)
		}
	}
	if body := r.GetBody(); len(body) > 0 {
		if rawValues, _ := url.ParseQuery(string(body)); rawValues != nil {
			for key, vals := range rawValues {
				values[key] = append([]string(nil), vals...)
			}
		}
	}
	return values
}

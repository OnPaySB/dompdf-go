// The render request shared by the worker's render frame and the JSON file of
// `dompdf render --request`: what the PHP client sends for one document.

package main

// renderRequest is one document to render. Its JSON keys are:
//
//	"options":    dompdf option names (the set() mapping)
//	"paper":      [size, orientation] as Dompdf::setPaper
//	"base_path":  the base path for relative URLs
//	"protocol":   the protocol for relative URLs (Dompdf::setProtocol)
//	"base_host":  the base host for relative URLs (Dompdf::setBaseHost)
//	"encoding":   the loadHtml encoding
//	"info":       [[label, value], ...] as Dompdf::addInfo, before rendering
//	"canvas":     page_text/page_line operations after rendering
//	"encryption": {"password", "owner_password", "permissions"} as
//	              Cpdf::setEncryption, after rendering
//	"compress":   false to turn off stream compression (output's "compress")
type renderRequest struct {
	config     map[string]any
	paper      []any
	canvas     []any
	basePath   string
	protocol   string
	baseHost   string
	encoding   string
	info       [][2]string
	encryption *encryptionRequest
	compress   bool
}

// encryptionRequest is the argument list of Cpdf::setEncryption.
type encryptionRequest struct {
	password      string
	ownerPassword string
	permissions   []string
}

// parseRequest reads a render request from its decoded JSON.
func parseRequest(msg map[string]any) renderRequest {
	req := renderRequest{config: map[string]any{}, compress: true}
	if opts, ok := msg["options"].(map[string]any); ok {
		for k, v := range opts {
			req.config[k] = v
		}
	}
	req.paper, _ = msg["paper"].([]any)
	req.canvas, _ = msg["canvas"].([]any)
	req.basePath, _ = msg["base_path"].(string)
	req.protocol, _ = msg["protocol"].(string)
	req.baseHost, _ = msg["base_host"].(string)
	req.encoding, _ = msg["encoding"].(string)
	if list, ok := msg["info"].([]any); ok {
		for _, item := range list {
			pair, _ := item.([]any)
			if len(pair) != 2 {
				continue
			}
			label, _ := pair[0].(string)
			value, _ := pair[1].(string)
			req.info = append(req.info, [2]string{label, value})
		}
	}
	if enc, ok := msg["encryption"].(map[string]any); ok {
		e := &encryptionRequest{}
		e.password, _ = enc["password"].(string)
		e.ownerPassword, _ = enc["owner_password"].(string)
		if perms, ok := enc["permissions"].([]any); ok {
			for _, p := range perms {
				if s, ok := p.(string); ok {
					e.permissions = append(e.permissions, s)
				}
			}
		}
		req.encryption = e
	}
	switch c := msg["compress"].(type) {
	case bool:
		req.compress = c
	case float64:
		req.compress = c != 0
	}
	return req
}

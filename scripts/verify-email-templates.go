// Standalone validation against the same Go html/template syntax used by Auth.
// Executes no network requests and uses only an example.invalid fixture URL.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		panic("workspace unavailable")
	}
	preview := filepath.Join(root, "artifacts", "email-preview")
	if err = os.MkdirAll(preview, 0755); err != nil {
		panic("preview directory unavailable")
	}
	count := 0
	for _, locale := range []string{"id", "en"} {
		for _, kind := range []string{"confirmation", "recovery"} {
			file := filepath.Join(root, "deployments", "supabase", "email", locale, kind+".html")
			raw, readErr := os.ReadFile(file)
			if readErr != nil {
				panic("template unavailable")
			}
			if !bytes.Contains(raw, []byte("{{ .ConfirmationURL }}")) || bytes.Contains(raw, []byte("<script")) || bytes.Contains(raw, []byte("<form")) {
				panic("unexpected template content")
			}
			t, parseErr := template.New(kind).Option("missingkey=error").Parse(string(raw))
			if parseErr != nil {
				panic("template parse failed")
			}
			var rendered bytes.Buffer
			if err = t.Execute(&rendered, map[string]string{"ConfirmationURL": "https://example.invalid/verify?token=fixture-only&type=" + kind + "&redirect_to=https://nusa-staging.vercel.app/" + locale + "/account"}); err != nil {
				panic("template render failed")
			}
			if strings.Contains(rendered.String(), "{{") || !strings.Contains(rendered.String(), "fixture-only") || strings.Contains(rendered.String(), "ZgotmplZ") {
				panic("confirmation link invalid")
			}
			if err = os.WriteFile(filepath.Join(preview, locale+"-"+kind+".html"), rendered.Bytes(), 0644); err != nil {
				panic("preview unavailable")
			}
			count++
		}
	}
	result, _ := json.Marshal(map[string]any{"templates_verified": count, "go_html_template": true, "emails_sent": 0, "provider_settings_changed": false, "preview_directory": "artifacts/email-preview"})
	fmt.Println(string(result))
}

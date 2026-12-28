package mcpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/joek/combnote/internal/api"
)

// TestConflict uses a fake API, because the record must change between two requests of a tool.
func TestConflict(t *testing.T) {
	spec, err := api.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	types, err := loadTypes(spec)
	if err != nil {
		t.Fatal(err)
	}
	var sent M
	crash := false
	fake := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if crash {
			panic("test")
		}
		if r.Method == http.MethodGet {
			w.Header().Set("ETag", `"3"`)
			fmt.Fprint(w, `{"id":"x","version":3,"name":"Garden","notes":"Shady"}`)
			return
		}
		if r.Header.Get("If-Match") != `"3"` || r.Header.Get("Authorization") != "Bearer cn_x" {
			t.Errorf("unexpected headers: %v", r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusPreconditionFailed)
		fmt.Fprint(w, `{"type":"about:blank","title":"","status":412,"code":"version_mismatch","detail":"The record has been changed in the meantime."}`)
	})
	s := &server{api: fake, types: types}
	update := s.updateTool(&caller{api: fake, authorization: "Bearer cn_x"})
	call := func() string {
		t.Helper()
		arguments := fmt.Sprintf(`{"type":"apiary","id":"%s","changes":{"name":"Forest"}}`, uuid.NewString())
		result, err := update.handle(t.Context(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(arguments)}})
		if err != nil || !result.IsError {
			t.Fatalf("got %+v, %v", result, err)
		}
		return result.Content[0].(*mcp.TextContent).Text
	}
	if text := call(); !strings.Contains(text, "version_mismatch") {
		t.Errorf("got %q", text)
	}
	if len(sent) != 2 || sent["name"] != "Forest" || sent["notes"] != "Shady" {
		t.Errorf("sent %v", sent)
	}
	crash = true // must not end the server
	if text := call(); text != "An unexpected error occurred." {
		t.Errorf("got %q", text)
	}
}

type M = map[string]any

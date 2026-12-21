package management

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	sdkAuth "github.com/router-for-me/CLIProxyAPI/v8/sdk/auth"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestDailiMergeAuthMetadataPreservesCanonicalAndLegacySettings(t *testing.T) {
	for _, pooled := range []bool{false, true} {
		name := "regular"
		if pooled {
			name = "pooled"
		}
		t.Run(name, func(t *testing.T) {
			activeDir := t.TempDir()
			canonicalDir := activeDir
			store := sdkAuth.NewFileTokenStore()
			if pooled {
				canonicalDir = t.TempDir()
				store = sdkAuth.NewPooledFileTokenStore(activeDir, canonicalDir)
			}
			for file, content := range map[string]string{
				filepath.Join(activeDir, "account"):      `{"type":"codex","prefix":"legacy","note":"keep legacy note"}`,
				filepath.Join(activeDir, "account.json"): `{"type":"codex","prefix":"stale projection"}`,
			} {
				if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(canonicalDir, "account.json"), []byte(`{"type":"codex","prefix":"canonical"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			h := NewHandler(&config.Config{AuthDir: activeDir}, "", nil)
			h.tokenStore = store
			record := &coreauth.Auth{ID: "account", Provider: "codex", FileName: "account"}
			h.mergeExistingAuthFileMetadata(record)
			if record.Metadata["prefix"] != "canonical" || record.Metadata["note"] != "keep legacy note" {
				t.Fatalf("merged metadata = %#v; want canonical prefix and legacy note", record.Metadata)
			}
		})
	}
}

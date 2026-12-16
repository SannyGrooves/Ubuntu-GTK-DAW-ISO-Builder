package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"isobuilder/engine"
)

// Per-stage checkpoint hashes (v2 U2, D-025). A stage's hash covers only what it can depend
// on: its own script, lib.sh and jget.py (every script sources them), the helpers it declares
// in Uses, the build.json values it declares in Reads, and the previous stage's hash. So a
// change to 70-boot.sh reruns boot and what follows, not the extract and chroot stages.
// TestStageDeclarations fails when a script uses a helper or reads a key its stage does not
// declare, so the declarations cannot drift from the scripts.

// Read markers besides build.json key paths.
const (
	readAll     = "*"        // the whole build.json (inline Python that loads it)
	readOverlay = "@overlay" // <work>/input/overlay; "@overlay:<prefix>" limits it to files under <layer>/<path prefix>
	readBundles = "@bundles" // <work>/input/bundles
)

// commonUses and commonReads apply to every stage: lib.sh sources jget.py and reads these.
var (
	commonUses  = []string{"lib.sh", "lib/jget.py"}
	commonReads = []string{"work", "source.iso", "os.id"}
)

// hashInputs is what Prepare keeps for the stage hashes.
type hashInputs struct {
	input   map[string]any
	raw     []byte
	overlay string            // digest of the overlay files
	ovFiles map[string]string // "<layer>/<path>" -> content
	bundles string            // digest of the bundle files
}

func digestOverlay(files map[string]string) string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		h.Write([]byte(k + "\x00" + files[k] + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func digestDir(dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		h.Write([]byte(filepath.ToSlash(rel) + "\x00"))
		h.Write(b)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

// lookup returns the JSON encoding of the value at a dotted key path, or "null".
func lookup(in map[string]any, key string) string {
	var cur any = in
	for _, part := range strings.Split(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return "null"
		}
		cur = m[part]
	}
	b, _ := json.Marshal(cur) // map keys are sorted, so this is canonical
	return string(b)
}

// stageHash is the checkpoint hash of st given the previous stage's hash.
func stageHash(prev string, st Stage, hi *hashInputs) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00", prev, st.ID, strings.Join(st.Args, " "))
	files := append(append([]string{st.Script}, commonUses...), st.Uses...)
	for _, f := range files {
		b, err := engine.Files.ReadFile(f)
		if err != nil {
			return "", fmt.Errorf("stage %s: engine file %s: %w", st.ID, f, err)
		}
		fmt.Fprintf(h, "file %s %d\x00", f, len(b))
		h.Write(b)
	}
	for _, k := range append(append([]string(nil), commonReads...), st.Reads...) {
		switch k {
		case readAll:
			fmt.Fprintf(h, "input %d\x00", len(hi.raw))
			h.Write(hi.raw)
		case readOverlay:
			fmt.Fprintf(h, "overlay %s\x00", hi.overlay)
		case readBundles:
			fmt.Fprintf(h, "bundles %s\x00", hi.bundles)
		default:
			if pfx, ok := strings.CutPrefix(k, readOverlay+":"); ok {
				sub := map[string]string{}
				for f, c := range hi.ovFiles {
					if strings.HasPrefix(f, pfx) {
						sub[f] = c
					}
				}
				fmt.Fprintf(h, "overlay %s %s\x00", pfx, digestOverlay(sub))
				continue
			}
			fmt.Fprintf(h, "key %s=%s\x00", k, lookup(hi.input, k))
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

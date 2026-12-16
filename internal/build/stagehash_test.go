package build

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"isobuilder/engine"
)

var (
	reHelper  = regexp.MustCompile(`lib/[A-Za-z0-9_-]+\.(?:py|sh)`)
	reJget    = regexp.MustCompile(`jget\s+"?([A-Za-z0-9_.]+?)\.?(?:\$|"|\s|\)|$)`)
	reInput   = regexp.MustCompile(`\$\{?INPUT\}?[^_]`)
	reOverlay = regexp.MustCompile(`INPUT_DIR\}?/overlay`)
	reBundles = regexp.MustCompile(`INPUT_DIR\}?/bundles`)
	reVendor  = regexp.MustCompile(`vendor/[A-Za-z0-9_.-]+\.[a-z]+`)
)

// helperInput lists the keys a helper reads when a script hands it the whole input
// ("${INPUT}"). Such a line needs those keys declared instead of "*".
// TestHelperInputKeys checks each key against the helper's source.
var helperInput = map[string][]string{
	"lib/iconpack.py": {"theme.icon_map"},
}

// undeclared lists what a script uses or reads that st does not declare.
func undeclared(st Stage, script string) []string {
	uses := map[string]bool{}
	for _, u := range append(append([]string(nil), commonUses...), st.Uses...) {
		uses[u] = true
	}
	reads := append(append([]string(nil), commonReads...), st.Reads...)
	covered := func(key string) bool {
		for _, r := range reads {
			if r == readAll || r == key || strings.HasPrefix(key, r+".") {
				return true
			}
		}
		return false
	}
	has := func(m string) bool {
		for _, r := range reads {
			if r == m || strings.HasPrefix(r, m+":") || r == readAll && m != readOverlay && m != readBundles {
				return true
			}
		}
		return false
	}
	var miss []string
	for _, h := range reHelper.FindAllString(script, -1) {
		if !uses[h] {
			miss = append(miss, "uses "+h)
		}
	}
	for _, m := range reJget.FindAllStringSubmatch(script, -1) {
		if !covered(m[1]) {
			miss = append(miss, "reads "+m[1])
		}
	}
	for _, l := range strings.Split(script, "\n") {
		if !reInput.MatchString(l) {
			continue
		}
		var keys []string
		for _, h := range reHelper.FindAllString(l, -1) {
			keys = append(keys, helperInput[h]...)
		}
		if keys == nil {
			if !has(readAll) {
				miss = append(miss, "reads the whole input")
			}
			continue
		}
		for _, k := range keys {
			if !covered(k) {
				miss = append(miss, "reads "+k)
			}
		}
	}
	for _, v := range reVendor.FindAllString(script, -1) {
		if !uses[v] {
			miss = append(miss, "uses "+v)
		}
	}
	if reOverlay.MatchString(script) && !has(readOverlay) {
		miss = append(miss, "reads "+readOverlay)
	}
	if reBundles.MatchString(script) && !has(readBundles) {
		miss = append(miss, "reads "+readBundles)
	}
	sort.Strings(miss)
	return miss
}

func TestStageDeclarations(t *testing.T) {
	seen := map[string]bool{}
	for _, st := range append(Stages(true, true), SimulateStages()...) {
		if seen[st.ID+st.Script] {
			continue
		}
		seen[st.ID+st.Script] = true
		b, err := engine.Files.ReadFile(st.Script)
		if err != nil {
			t.Fatalf("%s: %v", st.ID, err)
		}
		// Comments may name helpers or keys; only code counts.
		var code []string
		for _, l := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(l), "#") {
				code = append(code, l)
			}
		}
		if miss := undeclared(st, strings.Join(code, "\n")); len(miss) > 0 {
			t.Errorf("stage %s (%s) does not declare: %s", st.ID, st.Script, strings.Join(miss, ", "))
		}
	}
}

func TestHelperInputKeys(t *testing.T) {
	for h, keys := range helperInput {
		b, err := engine.Files.ReadFile(h)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range keys {
			var idx []string
			for _, part := range strings.Split(k, ".") {
				idx = append(idx, `["`+part+`"]`)
			}
			if !strings.Contains(string(b), strings.Join(idx, "")) {
				t.Errorf("%s does not read %s as declared in helperInput", h, k)
			}
		}
	}
}

func TestDeclarationCheckCatchesPlantedDependency(t *testing.T) {
	st := Stage{ID: "x", Script: "x.sh", Reads: []string{"audio.enabled"}}
	script := `python3 -I "${ENGINE_DIR}/lib/seed.py" "${ROOT}"
v=$(jget audio.quantum)
w=$(jget audio.enabled)
cp -r "${INPUT_DIR}/overlay" /x
cp "${ENGINE_DIR}/vendor/wall.jpg" /x`
	got := strings.Join(undeclared(st, script), "; ")
	for _, want := range []string{"uses lib/seed.py", "reads audio.quantum", "reads @overlay", "uses vendor/wall.jpg"} {
		if !strings.Contains(got, want) {
			t.Errorf("planted %q not caught: %s", want, got)
		}
	}
	if strings.Contains(got, "audio.enabled") {
		t.Errorf("declared key reported: %s", got)
	}
}

func TestStageHashOnlyChangesForWhatAStageReads(t *testing.T) {
	base := map[string]any{"work": "/w", "source": map[string]any{"iso": "/i.iso", "suite": "noble"}, "os": map[string]any{"id": "x"},
		"audio": map[string]any{"enabled": true, "packages": []any{"rtirq-init"}}, "kernel_params": []any{"threadirqs"}}
	hi := &hashInputs{input: base, raw: []byte("{}")}
	stages := Stages(false, false)
	chain := func(hi *hashInputs) map[string]string {
		out := map[string]string{}
		prev := "v2"
		for _, st := range stages {
			h, err := stageHash(prev, st, hi)
			if err != nil {
				t.Fatal(err)
			}
			out[st.ID], prev = h, h
		}
		return out
	}
	a := chain(hi)
	changed := map[string]any{}
	for k, v := range base {
		changed[k] = v
	}
	changed["audio"] = map[string]any{"enabled": true, "packages": []any{"rtirq-init", "x"}}
	b := chain(&hashInputs{input: changed, raw: []byte("{}")})
	for _, id := range []string{"verify-source", "analyze", "extract", "fetch-pinned", "chroot-up", "theme"} {
		if a[id] != b[id] {
			t.Errorf("%s rehashed by an audio change", id)
		}
	}
	for _, id := range []string{"audio", "legacy", "boot", "verify"} {
		if a[id] == b[id] {
			t.Errorf("%s not rehashed after an audio change", id)
		}
	}
}

func TestThemeHashIgnoresUnrelatedOverlayFiles(t *testing.T) {
	var theme Stage
	for _, st := range Stages(false, false) {
		if st.ID == "theme" {
			theme = st
		}
	}
	mk := func(files map[string]string) *hashInputs {
		o, _ := digestOverlay(files), 0
		return &hashInputs{input: map[string]any{}, raw: []byte("{}"), overlay: o, ovFiles: files}
	}
	schema := "root/usr/share/glib-2.0/schemas/99_x.gschema.override"
	a, _ := stageHash("p", theme, mk(map[string]string{schema: "s1", "root/etc/security/limits.d/x.conf": "a"}))
	b, _ := stageHash("p", theme, mk(map[string]string{schema: "s1", "root/etc/security/limits.d/x.conf": "b"}))
	c, _ := stageHash("p", theme, mk(map[string]string{schema: "s2", "root/etc/security/limits.d/x.conf": "b"}))
	if a != b {
		t.Error("theme rehashed by an audio overlay file")
	}
	if b == c {
		t.Error("theme not rehashed by its own schema override")
	}
}

func TestRestartIndex(t *testing.T) {
	stages := Stages(false, false)
	hashes := make([]string, len(stages))
	idx := map[string]int{}
	var all State
	for i, st := range stages {
		hashes[i] = "h-" + st.ID
		idx[st.ID] = i
		all.set(Checkpoint{Stage: st.ID, Hash: hashes[i]})
	}
	if got := restartIndex(stages, hashes, all); got != len(stages) {
		t.Fatalf("all done: want %d, got %d", len(stages), got)
	}
	changed := func(id string) []string {
		h := append([]string(nil), hashes...)
		for i := idx[id]; i < len(h); i++ {
			h[i] += "-new"
		}
		return h
	}
	if got := restartIndex(stages, changed("boot"), all); got != idx["boot"] {
		t.Errorf("boot input changed: want boot, got %s", stages[got].ID)
	}
	if got := restartIndex(stages, changed("audio"), all); got != idx["extract"] {
		t.Errorf("audio input changed: want a fresh extract, got %s", stages[got].ID)
	}
	partial := State{}
	for _, id := range []string{"verify-source", "analyze", "extract", "fetch-pinned", "chroot-up", "theme"} {
		partial.set(Checkpoint{Stage: id, Hash: hashes[idx[id]]})
	}
	if got := restartIndex(stages, hashes, partial); got != idx["audio"] {
		t.Errorf("audio never finished: want resume at audio, got %s", stages[got].ID)
	}
}

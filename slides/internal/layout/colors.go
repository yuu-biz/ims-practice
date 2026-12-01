package layout

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed themes/*.json
var palettes embed.FS

const DefaultTheme = "editorial"

// ColorTokens are the resolved component colours, in the hexadecimal RGB
// shared by SVG, CSS and DrawingML. The CLI selects a palette before layout.
type ColorTokens struct {
	Name             string
	Scheme           string
	ColorText        string
	ColorMuted       string
	ColorAccent      string
	ColorRule        string
	ColorCodeFill    string
	ColorCodeLine    string
	ColorHeaderFill  string
	ColorPanelFill   string
	ColorPaper       string
	ColorOnAccent    string
	ColorLifeline    string
	ColorNoteFill    string
	ColorNoteLine    string
	ColorLink        string
	ColorStage       string
	ColorNodeFill    string
	ColorNodeLine    string
	ColorFocusFill   string
	ColorFocusLine   string
	ColorDimLine     string
	ColorDimText     string
	ColorInk         string
	ColorGroupLine   string
	ColorProcessFill string
	ColorProcessLine string
	ColorError       string
	ColorSuccess     string
	ColorChrome      string
	ColorOnChrome    string
	FamilyColors     map[string]string
}

// ThemeNames lists the palettes compiled into the generator.
func ThemeNames() []string {
	files, _ := fs.Glob(palettes, "themes/*.json")
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimSuffix(strings.TrimPrefix(f, "themes/"), ".json"))
	}
	return names
}

// LoadColors resolves primitive pigments through semantic roles. Components
// share these bindings in all formats, including the protocol legends.
func LoadColors(name string) (ColorTokens, error) {
	var t ColorTokens
	if !fs.ValidPath(name) || strings.Contains(name, "/") {
		return t, fmt.Errorf("invalid theme name %q", name)
	}
	raw, err := palettes.ReadFile("themes/" + name + ".json")
	if err != nil {
		return t, fmt.Errorf("unknown theme %q (choose %s)", name, strings.Join(ThemeNames(), ", "))
	}
	var palette struct {
		Scheme    string
		Primitive map[string]string
		Semantic  map[string]string
	}
	if err := json.Unmarshal(raw, &palette); err != nil {
		return t, fmt.Errorf("theme %s: %w", name, err)
	}
	if palette.Scheme != "dark" && palette.Scheme != "light" {
		return t, fmt.Errorf("theme %s: scheme must be light or dark", name)
	}
	roles := make(map[string]string)
	for _, role := range strings.Fields("paper stage raised inverse inset text secondary quiet accent stroke divider focusFill focus process workFill sip link media success http error chrome chromeText diameter") {
		pigment := palette.Semantic[role]
		value := palette.Primitive[pigment]
		if _, err := hex.DecodeString(value); err != nil || len(value) != 6 {
			return t, fmt.Errorf("theme %s: %s requires a primitive RGB colour, found %q (%q)", name, role, pigment, value)
		}
		roles[role] = strings.ToUpper(value)
	}
	return ColorTokens{
		Name:             name,
		Scheme:           palette.Scheme,
		ColorText:        roles["text"],
		ColorMuted:       roles["secondary"],
		ColorInk:         roles["text"],
		ColorAccent:      roles["accent"],
		ColorRule:        roles["divider"],
		ColorPaper:       roles["paper"],
		ColorCodeFill:    roles["stage"],
		ColorCodeLine:    roles["divider"],
		ColorHeaderFill:  roles["inset"],
		ColorPanelFill:   roles["stage"],
		ColorOnAccent:    roles["inverse"],
		ColorLifeline:    roles["stroke"],
		ColorNoteFill:    roles["workFill"],
		ColorNoteLine:    roles["process"],
		ColorLink:        roles["link"],
		ColorStage:       roles["stage"],
		ColorNodeFill:    roles["raised"],
		ColorNodeLine:    roles["stroke"],
		ColorFocusFill:   roles["focusFill"],
		ColorFocusLine:   roles["focus"],
		ColorDimLine:     roles["stroke"],
		ColorDimText:     roles["quiet"],
		ColorGroupLine:   roles["stroke"],
		ColorProcessFill: roles["workFill"],
		ColorProcessLine: roles["process"],
		ColorSuccess:     roles["success"],
		ColorError:       roles["error"],
		ColorChrome:      roles["chrome"],
		ColorOnChrome:    roles["chromeText"],
		FamilyColors: map[string]string{
			"sip": roles["sip"], "diameter": roles["diameter"], "media": roles["media"],
			"http": roles["http"], "dns": roles["secondary"], "other": roles["text"],
			"relation": roles["quiet"], "process": roles["process"], "flow": roles["process"], "value": roles["process"],
		},
	}, nil
}

// Colors is set at the CLI boundary, before any pages are laid out. A single
// generation uses one palette for its master, shapes, diagrams and labels.
var Colors = func() ColorTokens {
	t, err := LoadColors(DefaultTheme)
	if err != nil {
		panic(err)
	}
	return t
}()

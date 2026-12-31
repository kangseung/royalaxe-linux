// Package devices holds the ROYALAXE model identities recovered from the
// official macOS client's public device table.
package devices

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	RoyalaxeVendor = 0x3151
	E75WiredVendor = 0x1ca6
	E75WiredPID    = 0x4e01
)

// Model is a model identity reported by the keyboard's GET_INFOR (0x8f)
// command. Product IDs are shared by many models, so the model ID is the
// useful discriminator.
type Model struct {
	ModelID     int    `json:"modelId"`
	DisplayName string `json:"displayName"`
	Internal    string `json:"internalName"`
	ProductID   int    `json:"productId"`
}

//go:embed models.json
var modelsJSON []byte

var (
	modelsByID map[int]Model
	pids       map[int]bool
)

func init() {
	var all []Model
	if err := json.Unmarshal(modelsJSON, &all); err != nil {
		panic(fmt.Sprintf("invalid embedded model table: %v", err))
	}
	modelsByID = make(map[int]Model, len(all))
	pids = make(map[int]bool)
	for _, m := range all {
		modelsByID[m.ModelID] = m
		pids[m.ProductID] = true
	}
}

// IsKnownOD returns whether the vendor/product pair appears in the official
// macOS client's ROYALAXE device list, or is the E75 wired identity listed in
// the official Windows client's KB.ini.
func IsKnownOD(vendor, product uint16) bool {
	if vendor == RoyalaxeVendor && pids[int(product)] {
		return true
	}
	return vendor == E75WiredVendor && product == E75WiredPID
}

// Lookup returns the model identity for a reported GET_INFOR model ID.
func Lookup(modelID int) (Model, bool) {
	m, ok := modelsByID[modelID]
	return m, ok
}

// HintForPID returns the distinct display names associated with a product ID.
// It is only a hint: GET_INFOR is required to identify the exact model.
func HintForPID(product uint16) []string {
	seen := make(map[string]bool)
	var names []string
	for _, m := range modelsByID {
		if m.ProductID != int(product) || seen[m.DisplayName] {
			continue
		}
		seen[m.DisplayName] = true
		names = append(names, m.DisplayName)
	}
	sort.Strings(names)
	return names
}

func (m Model) String() string {
	return fmt.Sprintf("%s (%s, id %d)", m.DisplayName, m.Internal, m.ModelID)
}

func HintString(product uint16) string {
	return strings.Join(HintForPID(product), ", ")
}

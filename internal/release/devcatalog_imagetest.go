//go:build imagetest

package release

import (
	"encoding/json"
	"os"
)

// In test builds (-tags imagetest) YUZ_CATALOG names a local, unsigned list to use instead of the published one,
// so the screens can be tried before a list is published. Normal builds never read it.
func devCatalog() (*Catalog, bool) {
	p := os.Getenv("YUZ_CATALOG")
	if p == "" {
		return nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var c Catalog
	if json.Unmarshal(b, &c) != nil {
		return nil, false
	}
	c.clean()
	return &c, len(c.Systems) > 0
}

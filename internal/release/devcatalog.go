//go:build !imagetest

package release

func devCatalog() (*Catalog, bool) { return nil, false }

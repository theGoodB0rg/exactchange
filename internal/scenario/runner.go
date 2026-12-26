package scenario

// RunAll executes every scenario in the catalog against the target the client
// points at, giving each a fresh account so results never bleed together.
// It is the one place both the CLI and the API call, so they always test the
// exact same thing in the exact same way.
func RunAll(c *Client) []Result {
	cat := Catalog()
	results := make([]Result, 0, len(cat))
	for _, s := range cat {
		results = append(results, Run(c, s, NewAccount("merchant")))
	}
	return results
}

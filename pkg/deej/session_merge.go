package deej

// mergeKeys lists each app key once, in the order it first appears
func mergeKeys(keys []string) []string {
	seen := make(map[string]bool, len(keys))
	merged := make([]string, 0, len(keys))
	for _, key := range keys {
		if !seen[key] {
			seen[key] = true
			merged = append(merged, key)
		}
	}
	return merged
}

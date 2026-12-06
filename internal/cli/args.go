package cli

// Arg is args[i], or nothing when there are fewer words.
func Arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// First is the first of values that is not empty: a setting, then its default.
func First(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

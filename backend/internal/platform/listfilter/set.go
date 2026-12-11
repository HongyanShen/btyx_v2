package listfilter

import (
	"net/url"
	"slices"
	"strings"
)

// Set represents one column's membership condition. An empty set leaves the column unrestricted.
type Set struct {
	Values  []string
	Exclude bool
}

func Read(params url.Values, key, all string) Set {
	raw, exclude := params["not_"+key]
	if !exclude {
		raw = params[key]
	}

	set := Set{}
	for _, value := range raw {
		value = strings.TrimSpace(value)
		if value != "" && value != all && !slices.Contains(set.Values, value) {
			set.Values = append(set.Values, value)
		}
	}

	set.Exclude = exclude && len(set.Values) > 0
	return set
}

func (set Set) Matches(value string) bool {
	return len(set.Values) == 0 || slices.Contains(set.Values, value) != set.Exclude
}

func (set Set) Write(params url.Values, key, all string) {
	if len(set.Values) == 0 {
		if all != "" {
			params.Set(key, all)
		}

		return
	}

	if set.Exclude {
		key = "not_" + key
	}

	for _, value := range set.Values {
		params.Add(key, value)
	}
}

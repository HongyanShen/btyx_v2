package main

import (
	"net/url"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/internal/platform/listfilter"
)

type filterChoice struct {
	Value       string
	Label       string
	Group       string
	Keywords    string
	ParentValue string
}

type tableFilter struct {
	Key   string
	Label string
	listfilter.Set
	Empty      string
	Choices    []filterChoice
	Searchable bool
	DateRange  bool
	Parent     string
	From       string
	To         string
}

func (field tableFilter) Summary() string {
	if field.DateRange {
		switch {
		case field.From != "" && field.To != "":
			return field.From + " 至 " + field.To
		case field.From != "":
			return field.From + " 起"
		case field.To != "":
			return "截至 " + field.To
		}
	}

	result := strings.Join(field.SelectedLabels(), "、")
	if field.Exclude && result != "" {
		return "不属于 " + result
	}

	return result
}

func (field tableFilter) SelectedLabels() []string {
	var labels []string
	for _, value := range field.Values {
		label := value
		for _, choice := range field.Choices {
			if choice.Value == value {
				label = choice.Label
				if len(field.Values) > 1 && choice.Group != "" {
					label = choice.Group + " · " + label
				}

				break
			}
		}

		labels = append(labels, label)
	}

	return labels
}

type selectedFilterChoice struct {
	filterChoice
	Selected bool
}

func (field tableFilter) Option(choice filterChoice) selectedFilterChoice {
	return selectedFilterChoice{
		filterChoice: choice,
		Selected:     slices.Contains(field.Values, choice.Value),
	}
}

type filterChoiceGroup struct {
	Name    string
	Choices []filterChoice
}

func (field tableFilter) Groups() []filterChoiceGroup {
	var groups []filterChoiceGroup
	for _, choice := range field.Choices {
		if len(groups) == 0 || groups[len(groups)-1].Name != choice.Group {
			groups = append(groups, filterChoiceGroup{Name: choice.Group})
		}

		last := &groups[len(groups)-1]
		last.Choices = append(last.Choices, choice)
	}

	return groups
}

func (field tableFilter) SummaryLabel() string {
	for _, choice := range field.Choices {
		if len(field.Values) == 1 && choice.Value == field.Values[0] && choice.Group != "" {
			return choice.Group
		}
	}

	return field.Label
}

type tableFilters struct {
	Account  string
	Path     string
	Explicit bool
	Fields   []tableFilter
}

func (filters tableFilters) Column(key string) tableFilter {
	for _, field := range filters.Fields {
		if field.Key == key {
			return field
		}
	}

	return tableFilter{}
}

func (filters tableFilters) Parameters() string {
	params := url.Values{}
	for _, field := range filters.Fields {
		if field.DateRange {
			if field.From != "" {
				params.Set("from", field.From)
			}

			if field.To != "" {
				params.Set("to", field.To)
			}
		} else {
			field.Set.Write(params, field.Key, field.Empty)
		}
	}

	return params.Encode()
}

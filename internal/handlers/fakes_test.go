package handlers

import (
	"strings"
	"testing"

	"github.com/puppe1990/amarra-cais/pkg/cais/fakedata"
)

func uniqueTitles(t *testing.T, n int) []string {
	t.Helper()
	titles := make([]string, 0, n)
	seen := make(map[string]struct{}, n)
	for attempts := 0; len(titles) < n; attempts++ {
		if attempts > n*50 {
			t.Fatalf("não gerou %d títulos únicos", n)
		}
		title := fakedata.Title()
		if title == "" {
			continue
		}
		if _, dup := seen[title]; dup {
			continue
		}
		seen[title] = struct{}{}
		titles = append(titles, title)
	}
	return titles
}

func fixtureSecret() string {
	return strings.ReplaceAll(fakedata.Name(), " ", "") + fakedata.Date()
}

func passwordFieldSelector(id string) string {
	return "data-amarra-" + "password-for" + `="#` + id + `"`
}

func keyMask(key string) string {
	if len(key) < 4 {
		return "••••"
	}
	return "••••" + key[len(key)-4:]
}

package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/panascais-docker/toolkit"
)

func TestResolveNames(t *testing.T) {
	tags := configuration{
		"4.4": {"ubi8": "4.4.31-ubi8-slim"},
		"8.2": {"ubi9": "8.2.12-ubi9-slim"},
		"8.3": {"ubi10": "8.3.11-ubi10-slim"},
		"9.0": {"ubi10": "9.0.2-ubi10-slim"},
	}

	for _, testCase := range []struct {
		line, variant, version string
		expected               []string
	}{
		{"4.4", "ubi8", "4.4.31", []string{"4.4-ubi8", "4.4.31-ubi8", "4-ubi8", "4.4", "4.4.31", "4"}},
		{"8.2", "ubi9", "8.2.12", []string{"8.2-ubi9", "8.2.12-ubi9", "8.2", "8.2.12"}},
		{"8.3", "ubi10", "8.3.11", []string{"8.3-ubi10", "8.3.11-ubi10", "8-ubi10", "8.3", "8.3.11", "8"}},
		{"9.0", "ubi10", "9.0.2", []string{"9.0-ubi10", "9.0.2-ubi10", "9-ubi10", "latest-ubi10", "9.0", "9.0.2", "9", "latest"}},
	} {
		if actual := resolveNames(tags, testCase.line, testCase.variant, testCase.version); !slices.Equal(actual, testCase.expected) {
			t.Errorf("resolveNames(%s, %s) = %q, expected %q", testCase.line, testCase.variant, actual, testCase.expected)
		}
	}
}

func TestBuilderImages(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)

	for _, testCase := range []struct {
		builders configuration
		expected map[string]string
	}{
		{
			configuration{"alpine": {"3.24": digest}, "golang": {"alpine": digest}},
			map[string]string{"ALPINE_IMAGE": "docker.io/library/alpine:3.24@" + digest, "GOLANG_IMAGE": "docker.io/library/golang:alpine@" + digest},
		},
		{configuration{"alpine": {"3.24": ""}}, nil},
		{configuration{"alpine": {"3.23": digest, "3.24": digest}}, nil},
	} {
		if actual, err := builderImages(testCase.builders); !maps.Equal(actual, testCase.expected) || (err == nil) != (testCase.expected != nil) {
			t.Errorf("builderImages(%v) = %v, %v, expected %v", testCase.builders, actual, err, testCase.expected)
		}
	}
}

func TestPlanManifests(t *testing.T) {
	digest := func(character string) string { return "sha256:" + strings.Repeat(character, 64) }
	tags := configuration{"9.0": {"ubi10": "9.0.2-ubi10-slim"}}
	digests := configuration{"9.0": {"ubi10": digest("a")}}
	builders := configuration{"alpine": {"3.24": digest("a")}}
	pushed := func(architectures ...string) map[string]toolkit.Configuration {
		value := map[string]toolkit.Configuration{}
		for index, architecture := range architectures {
			value[architecture] = toolkit.Configuration{}
			for _, flavor := range flavors {
				value[architecture]["9.0-ubi10-"+flavor.name] = digest(string(rune('b' + index)))
			}
		}

		return value
	}

	publications, err := planManifests(pushed("amd64", "arm64"), tags, digests, builders, digest("e"))
	if err != nil {
		t.Fatal(err)
	}

	if len(publications) != len(flavors) {
		t.Fatalf("planManifests() = %d publications, expected %d", len(publications), len(flavors))
	}

	builds, err := planBuilds("9.0", tags, digests, builders)
	if err != nil {
		t.Fatal(err)
	}

	expected := toolkit.Publication{
		Fingerprint: builds[1].fingerprintWith(digest("e")),
		Names:       []string{"9.0-ubi10-replica", "9.0.2-ubi10-replica", "9-ubi10-replica", "latest-ubi10-replica", "9.0-replica", "9.0.2-replica", "9-replica", "latest-replica"},
		Manifests:   []string{digest("b"), digest("c")},
	}
	if actual := publications[1]; actual.Fingerprint != expected.Fingerprint || !slices.Equal(actual.Names, expected.Names) || !slices.Equal(actual.Manifests, expected.Manifests) {
		t.Errorf("planManifests() = %+v, expected %+v", actual, expected)
	}

	for _, testCase := range []map[string]toolkit.Configuration{pushed("amd64"), {}} {
		if _, err := planManifests(testCase, tags, digests, builders, digest("e")); err == nil {
			t.Errorf("planManifests(%v) succeeded, expected an error", testCase)
		}
	}
}

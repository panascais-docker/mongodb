package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestWithDefaults(t *testing.T) {
	for _, testCase := range []struct {
		arguments []string
		groups    [][]setting
		expected  []string
	}{
		{
			[]string{"mongod", "--timeStampFormat=iso8601-local", "--wiredTigerJournalCompressor", "snappy"},
			[][]setting{networkDefaults, storageDefaults, {{name: "directoryperdb"}}},
			[]string{
				"mongod", "--timeStampFormat=iso8601-local", "--wiredTigerJournalCompressor", "snappy",
				"--networkMessageCompressors", "zstd,snappy,zlib",
				"--wiredTigerCollectionBlockCompressor", "zstd",
				"--directoryperdb",
			},
		},
		{
			[]string{"mongod"},
			[][]setting{mongodDefaults(t.TempDir())},
			[]string{
				"mongod",
				"--networkMessageCompressors", "zstd,snappy,zlib",
				"--timeStampFormat", "iso8601-utc",
				"--wiredTigerJournalCompressor", "zstd",
				"--wiredTigerCollectionBlockCompressor", "zstd",
				"--setParameter", "periodicNoopIntervalSecs=1",
				"--directoryperdb",
				"--wiredTigerDirectoryForIndexes",
			},
		},
		{
			[]string{"mongod", "--setParameter", "periodicNoopIntervalSecs=5"},
			[][]setting{parameterDefaults},
			[]string{"mongod", "--setParameter", "periodicNoopIntervalSecs=5"},
		},
		{
			[]string{"mongod", "--setParameter", "enableTestCommands=1", "--setParameter=periodicNoopIntervalSecsExtra=1"},
			[][]setting{parameterDefaults, replicationDefaults},
			[]string{
				"mongod", "--setParameter", "enableTestCommands=1", "--setParameter=periodicNoopIntervalSecsExtra=1",
				"--setParameter", "periodicNoopIntervalSecs=1",
				"--oplogSize", "990",
			},
		},
		{
			[]string{"mongod", "--setParameter", "periodicNoopIntervalSecs=5"},
			[][]setting{parameterDefaults, replicationDefaults},
			[]string{"mongod", "--setParameter", "periodicNoopIntervalSecs=5", "--setParameter", "enableTestCommands=1", "--oplogSize", "990"},
		},
		{
			[]string{"mongod", "--setParameter=periodicNoopIntervalSecs=5", "--setParameter=enableTestCommands=0"},
			[][]setting{parameterDefaults, replicationDefaults},
			[]string{"mongod", "--setParameter=periodicNoopIntervalSecs=5", "--setParameter=enableTestCommands=0", "--oplogSize", "990"},
		},
		{
			[]string{"mongod", "--oplogSize=64"},
			[][]setting{parameterDefaults, replicationDefaults, cacheDefaults(nil, "2")},
			[]string{
				"mongod", "--oplogSize=64",
				"--setParameter", "periodicNoopIntervalSecs=1",
				"--setParameter", "enableTestCommands=1",
				"--wiredTigerCacheSizeGB", "2",
			},
		},
		{
			[]string{"mongod", "--wiredTigerCacheSizeGB", "1"},
			[][]setting{cacheDefaults(nil, "2")},
			[]string{"mongod", "--wiredTigerCacheSizeGB", "1"},
		},
	} {
		if actual := withDefaults(slices.Clone(testCase.arguments), testCase.groups...); !slices.Equal(actual, testCase.expected) {
			t.Errorf("withDefaults(%q) = %q, expected %q", testCase.arguments, actual, testCase.expected)
		}
	}
}

func TestCacheDefaults(t *testing.T) {
	for _, testCase := range []struct {
		arguments []string
		sizeGB    string
		expected  []setting
	}{
		{[]string{"mongod", "--quiet"}, "1.5", []setting{{"wiredTigerCacheSizeGB", "1.5"}}},
		{[]string{"mongod"}, "", nil},
		{[]string{"mongod", "--wiredTigerCacheSizePct", "10"}, "2", nil},
		{[]string{"mongod", "--wiredTigerCacheSizePct=10"}, "2", nil},
	} {
		if actual := cacheDefaults(testCase.arguments, testCase.sizeGB); !slices.Equal(actual, testCase.expected) {
			t.Errorf("cacheDefaults(%q, %q) = %+v, expected %+v", testCase.arguments, testCase.sizeGB, actual, testCase.expected)
		}
	}
}

func TestOverride(t *testing.T) {
	for _, testCase := range []struct {
		arguments []string
		overrides []string
		expected  []string
	}{
		{
			[]string{"--wiredTigerCacheSizeGB", "5.5", "--quiet"},
			nil,
			[]string{"--wiredTigerCacheSizeGB", "5.5", "--quiet"},
		},
		{
			[]string{"--wiredTigerCacheSizeGB", "5.5", "--quiet", "--oplogSize=64"},
			[]string{"--wiredTigerCacheSizeGB=0.5", "--oplogSize", "32"},
			[]string{"--quiet", "--wiredTigerCacheSizeGB=0.5", "--oplogSize", "32"},
		},
		{
			[]string{"--quiet", "--setParameter", "enableTestCommands=1", "--setParameter=periodicNoopIntervalSecs=5"},
			[]string{"--quiet", "--setParameter", "periodicNoopIntervalSecs=2"},
			[]string{"--setParameter", "enableTestCommands=1", "--quiet", "--setParameter", "periodicNoopIntervalSecs=2"},
		},
	} {
		if actual := override(testCase.arguments, testCase.overrides); !slices.Equal(actual, testCase.expected) {
			t.Errorf("override(%q, %q) = %q, expected %q", testCase.arguments, testCase.overrides, actual, testCase.expected)
		}
	}
}

func TestIPv6Defaults(t *testing.T) {
	if _, err := os.Stat("/proc/net"); err != nil {
		t.Skip("needs the Linux /proc/net")
	}

	var expected []setting
	if _, err := os.Stat("/proc/net/if_inet6"); err == nil {
		expected = []setting{{name: "ipv6"}}
	}

	if actual := ipv6Defaults(); !slices.Equal(actual, expected) {
		t.Errorf("ipv6Defaults() = %+v, expected %+v", actual, expected)
	}
}

func TestLayoutDefaults(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		options  bson.M
		expected []setting
	}{
		{"fresh", nil, []setting{{name: "directoryperdb"}, {name: "wiredTigerDirectoryForIndexes"}}},
		{"upstream layout", bson.M{"directoryPerDB": false, "directoryForIndexes": false}, nil},
		{"indexes only", bson.M{"directoryPerDB": false, "directoryForIndexes": true}, []setting{{name: "wiredTigerDirectoryForIndexes"}}},
	} {
		dbPath := t.TempDir()
		if testCase.options != nil {
			content, err := bson.Marshal(bson.M{"storage": bson.M{"engine": "wiredTiger", "options": testCase.options}})
			if err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(dbPath, "storage.bson"), content, 0o600); err != nil {
				t.Fatal(err)
			}
		}

		if actual := layoutDefaults(dbPath); !slices.Equal(actual, testCase.expected) {
			t.Errorf("%s: layoutDefaults() = %+v, expected %+v", testCase.name, actual, testCase.expected)
		}
	}
}

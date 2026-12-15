// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package plan

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestReadyOrderIncludesNewlyUnblockedSteps(t *testing.T) {
	t.Parallel()
	steps := []Step{
		{ID: "z"},
		{ID: "d", Deps: []string{"a"}},
		{ID: "c", Deps: []string{"a", "b"}},
		{ID: "b", Deps: []string{"a"}},
		{ID: "a"},
	}
	want := []string{"a", "b", "c", "d", "z"}
	for range len(steps) {
		got, err := TopologicalSort(steps)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("TopologicalSort = %v, %v; want %v", got, err, want)
		}
		steps = append(steps[1:], steps[0])
	}
}

func TestReadyOrderRejectsDuplicateIDs(t *testing.T) {
	t.Parallel()
	steps := []Step{{ID: "build"}, {ID: "test", Deps: []string{"build"}}, {ID: "test"}}
	if _, err := TopologicalSort(steps); err == nil || !strings.Contains(err.Error(), "duplicate step") {
		t.Fatalf("expected a duplicate step error, got %v", err)
	}
}

func BenchmarkTopologicalSort(b *testing.B) {
	run := func(b *testing.B, steps []Step) {
		b.ReportAllocs()
		for b.Loop() {
			order, err := TopologicalSort(steps)
			if err != nil || len(order) != len(steps) {
				b.Fatalf("ordered %d steps: %v", len(order), err)
			}
		}
	}
	for _, width := range []int{8, 256, 4096} {
		b.Run(fmt.Sprintf("fanout-%d", width), func(b *testing.B) {
			steps := []Step{{ID: "build"}}
			for i := width; i > 0; i-- {
				steps = append(steps, Step{ID: fmt.Sprintf("test-%04d", i), Deps: []string{"build"}})
			}
			run(b, steps)
		})
	}
	b.Run("independent-4096", func(b *testing.B) {
		steps := make([]Step, 4096)
		for i := range steps {
			steps[i].ID = fmt.Sprintf("test-%04d", len(steps)-i)
		}
		run(b, steps)
	})
}

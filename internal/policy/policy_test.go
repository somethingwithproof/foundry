// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package policy

import "testing"

func TestValidateStep(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		stepType string
		allow    bool
		wantErr  bool
	}{
		{"shell", false, false},
		{"plugin", false, false},
		{"script", false, true},
		{"script", true, false},
	} {
		err := Policy{AllowScriptSteps: tc.allow}.ValidateStep(tc.stepType, "build")
		if (err != nil) != tc.wantErr {
			t.Errorf("%s with allow_script_steps=%v: got %v", tc.stepType, tc.allow, err)
		}
	}
	// A missing policy section must stay restrictive.
	if err := (Policy{}).ValidateStep("script", "build"); err == nil {
		t.Error("the zero policy allowed a script step")
	}
}

// Copyright 2020 FairwindsOps Inc
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAuditExitSeverity(t *testing.T) {
	// Execute in a subprocess so Cobra and os.Exit behave as they do in the CLI.
	if args := os.Args[1:]; len(args) > 2 && args[1] == "--" {
		os.Args = append(os.Args[:1], args[2:]...)
		Execute("test")
		return
	}

	dir := t.TempDir()
	manifest := filepath.Join(dir, "pod.yaml")
	require.NoError(t, os.WriteFile(manifest, []byte(`apiVersion: v1
kind: Pod
metadata:
  name: example
spec:
  containers:
    - name: example
      image: nginx
`), 0600))

	const threshold = "--set-exit-code-on-severity="
	const danger = "--set-exit-code-on-danger"
	const score = "--set-exit-code-below-score=100"
	for _, tc := range []struct {
		name      string
		severity  string
		exemption string
		flags     []string
		code      int
		contains  string
		omits     string
	}{
		{name: "warning", severity: "warning", flags: []string{threshold + "warning"}, code: 3, contains: "cpuRequestsMissing"},
		{name: "warning below threshold", severity: "warning", flags: []string{threshold + "danger"}},
		{name: "danger", severity: "danger", flags: []string{threshold + "danger"}, code: 3},
		{name: "danger at warning threshold", severity: "danger", flags: []string{threshold + "warning"}, code: 3},
		{name: "exempt finding", severity: "danger", exemption: "exemptions:\n  - controllerNames: [example]\n    rules: [cpuRequestsMissing]\n", flags: []string{threshold + "warning"}},
		{name: "hidden warning", severity: "warning", flags: []string{threshold + "warning", "--severity=danger"}, code: 3, omits: "cpuRequestsMissing"},
		{name: "severity takes precedence", severity: "warning", flags: []string{threshold + "warning", score}, code: 3},
		{name: "score only", severity: "warning", flags: []string{threshold + "danger", score}, code: 4},
		{name: "legacy danger", severity: "danger", flags: []string{danger, score}, code: 3},
		{name: "no threshold", severity: "danger"},
		{name: "invalid value", severity: "warning", flags: []string{threshold + "ignore"}, code: 1, contains: "must be warning or danger"},
		{name: "explicit empty value", severity: "warning", flags: []string{threshold}, code: 1, contains: "must be warning or danger"},
		{name: "explicit false conflicts", severity: "warning", flags: []string{threshold + "warning", danger + "=false"}, code: 1, contains: "none of the others can be"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "polaris.yaml")
			require.NoError(t, os.WriteFile(configPath, []byte("checks:\n  cpuRequestsMissing: "+tc.severity+"\n"+tc.exemption), 0600))
			args := []string{"-test.run=^TestAuditExitSeverity$", "--", "audit", "--config", configPath, "--audit-path", manifest}
			output, err := exec.Command(os.Args[0], append(args, tc.flags...)...).CombinedOutput()
			if tc.code == 0 {
				require.NoError(t, err, "%s", output)
			} else {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, tc.code, exitErr.ExitCode(), "%s", output)
			}
			if tc.contains != "" {
				require.Contains(t, string(output), tc.contains)
			}
			if tc.omits != "" {
				require.NotContains(t, string(output), tc.omits)
			}
		})
	}
}

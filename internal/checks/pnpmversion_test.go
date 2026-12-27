package checks

import (
	"strings"
	"testing"
)

func TestPnpmVersionJudgesThePackageManagerOfPackageJSON(t *testing.T) {
	pinned := `"packageManager": "pnpm@` + PnpmVersion + `"`
	tests := []struct {
		name    string
		path    string
		content string
		deny    bool
	}{
		{"the pinned version", "package.json", "{\n  " + pinned + "\n}", false},
		{"the pinned version with the hash corepack adds", "package.json", `{"packageManager":"pnpm@` + PnpmVersion + `+sha512.abc123"}`, false},
		{"an older version", "package.json", `{"packageManager": "pnpm@10.28.2"}`, true},
		{"a newer version", "package.json", `{"packageManager": "pnpm@12.31.0"}`, true},
		{"a version that starts like the pinned one", "package.json", `{"packageManager": "pnpm@` + PnpmVersion + `1"}`, true},
		{"a range", "package.json", `{"packageManager": "pnpm@^10"}`, true},
		{"no version", "package.json", `{"packageManager": "pnpm"}`, true},
		{"another package manager", "package.json", `{"packageManager": "yarn@4.5.0"}`, true},
		{"an empty value", "package.json", `{"packageManager": ""}`, true},
		{"spaces around the colon", "package.json", `{"packageManager"  :  "pnpm@9.0.0"}`, true},
		{"a package of a workspace", "packages/api/package.json", `{"packageManager": "pnpm@9.0.0"}`, true},
		{"a windows path", `C:\proj\package.json`, `{"packageManager": "pnpm@9.0.0"}`, true},
		{"two values, one of them wrong", "package.json", pinned + ",\n" + `"packageManager": "pnpm@9.0.0"`, true},
		// An edit sends only the text it replaces, so a text without the
		// field says nothing about the file: the commit hook checks the file.
		{"an edit that does not touch the field", "package.json", `"scripts": {"lint": "eslint src"}`, false},
		{"an empty text", "package.json", "", false},
		{"another file that names a version", "README.md", `"packageManager": "pnpm@9.0.0"`, false},
		{"a file whose name only ends like it", "my-package.json", `{"packageManager": "pnpm@9.0.0"}`, false},
		{"a dependency inside node_modules", "node_modules/x/package.json", `{"packageManager": "pnpm@9.0.0"}`, false},
		// pnpm switches to the version of package.json unless a setting stops it.
		{"the switch turned off in .npmrc", ".npmrc", "manage-package-manager-versions=false", true},
		{"the switch turned off in the workspace file", "apps/pnpm-workspace.yaml", "managePackageManagerVersions: false", true},
		{"the switch left on", ".npmrc", "manage-package-manager-versions=true\nengine-strict=true", false},
		{"other settings", "pnpm-workspace.yaml", "minimumReleaseAge: 1440", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := PnpmVersionCheck(Edit(tt.content, tt.path), DefaultSettings())
			if v.Deny != tt.deny {
				t.Fatalf("deny = %v, want %v (%s)", v.Deny, tt.deny, v.UserMessage)
			}
			if v.Deny && !strings.Contains(v.AgentMessage, "pnpm@"+PnpmVersion) {
				t.Errorf("the denial does not name the version to use: %q", v.AgentMessage)
			}
		})
	}
}

func TestPnpmVersionJudgesCommandsThatChooseAVersion(t *testing.T) {
	tests := []struct {
		name    string
		command string
		deny    bool
	}{
		{"install", "pnpm install", false},
		{"add a package with a version", "pnpm add -D eslint@10.17.0", false},
		{"run a script", "pnpm run lint", false},
		{"corepack with the pinned version", "corepack use pnpm@" + PnpmVersion, false},
		{"dlx of the pinned version", "pnpm dlx pnpm@" + PnpmVersion + " install", false},
		{"corepack with another version", "corepack use pnpm@9.15.0", true},
		{"corepack prepare with another version", "corepack prepare pnpm@12.31.0 --activate", true},
		{"corepack with the latest tag", "corepack use pnpm@latest", true},
		{"corepack without a version", "corepack use pnpm", true},
		{"dlx of another version", "pnpm dlx pnpm@9 install", true},
		{"global install of another version", "pnpm add -g pnpm@12.31.0", true},
		{"quoted", `corepack use "pnpm@9.15.0"`, true},
		{"after another command", "git status && corepack use pnpm@9.15.0", true},
		{"self-update", "pnpm self-update", true},
		{"self-update to another version", "pnpm self-update 12", true},
		{"self-update to the pinned version", "pnpm self-update " + PnpmVersion, false},
		// Only the programs that choose the pnpm version are judged.
		{"text that names a version", "echo pnpm@9.15.0", false},
		{"a search", `grep -r "pnpm@9" docs`, false},
		{"a commit message", `git commit -m "chore: move to pnpm@12"`, false},
		{"corepack for another tool", "corepack enable", false},
		{"corepack that runs the project's pnpm", "corepack pnpm install", false},
		{"corepack that runs another pnpm", "corepack pnpm@9.15.0 install", true},
		{"corepack behind a launcher", "sudo corepack use pnpm@9.15.0", true},
		{"a windows executable", "corepack.cmd use pnpm@9.15.0", true},
		{"pnpx of another version", "pnpx pnpm@9 install", true},
		{"another version as an option value", "pnpm --package=pnpm@9 dlx pnpm i", true},
		{"corepack up", "corepack up", true},
		{"self-update through corepack", "corepack pnpm self-update", true},
		{"self-update after an option with a value", "pnpm --dir apps/web self-update", true},
		{"self-update to the pinned spec", "pnpm self-update pnpm@" + PnpmVersion, false},
		{"help of self-update", "pnpm self-update --help", false},
		{"global install without a version", "pnpm add -g pnpm", true},
		{"set another version in package.json", "pnpm pkg set packageManager=pnpm@9.0.0", true},
		{"set the pinned version in package.json", "pnpm pkg set packageManager=pnpm@" + PnpmVersion, false},
		{"delete the field", "pnpm pkg delete packageManager", true},
		{"turn the version switch off", "pnpm config set manage-package-manager-versions false", true},
		{"turn the version switch off with a variable", "npm_config_manage_package_manager_versions=false pnpm install", true},
		{"relax corepack with a variable", "COREPACK_ENABLE_STRICT=0 corepack pnpm install", true},
		// Ordinary work that names pnpm.
		{"ask the registry about a version", "pnpm view pnpm@9 time", false},
		{"ask why a version is installed", "pnpm why pnpm@9", false},
		{"install a package through corepack", "corepack pnpm install some-package", false},
		{"a scoped package of pnpm", "pnpm add @pnpm/lockfile-file@9.0.0", false},
		{"remove a global package", "pnpm remove -g typescript", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := PnpmVersionCheck(Action{Command: tt.command}, DefaultSettings())
			if v.Deny != tt.deny {
				t.Fatalf("deny = %v, want %v (%s)", v.Deny, tt.deny, v.UserMessage)
			}
			if v.Deny && !strings.Contains(v.AgentMessage, PnpmVersion) {
				t.Errorf("the denial does not name the version to use: %q", v.AgentMessage)
			}
		})
	}
}

func TestPnpmVersionFailsClosedOnACommandItCannotRead(t *testing.T) {
	if v := PnpmVersionCheck(Action{Command: `corepack use "pnpm@9`}, DefaultSettings()); !v.Deny {
		t.Error("a command that cannot be parsed was allowed")
	}
}

func TestThePinnedPnpmVersionIsExact(t *testing.T) {
	parts := strings.Split(PnpmVersion, ".")
	if len(parts) != 3 {
		t.Fatalf("PnpmVersion %q is not major.minor.patch", PnpmVersion)
	}
	for _, part := range parts {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			t.Fatalf("PnpmVersion %q is not an exact version", PnpmVersion)
		}
	}
}

func TestVerifyPackageManager(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		wantErr string
	}{
		{"the pinned version", `{"name":"x","packageManager":"pnpm@` + PnpmVersion + `"}`, ""},
		{"the pinned version with a hash", `{"packageManager":"pnpm@` + PnpmVersion + `+sha512.abc"}`, ""},
		{"another version", `{"packageManager":"pnpm@10.28.2"}`, "pnpm@10.28.2"},
		{"no field", `{"name":"x"}`, "packageManager"},
		{"a field that is not a text", `{"packageManager":10}`, "packageManager"},
		{"not JSON", `{"packageManager":`, "package.json"},
		{"a byte order mark and the pinned version", "\xef\xbb\xbf" + `{"packageManager":"pnpm@` + PnpmVersion + `"}`, ""},
		// The field only counts at the top of the file.
		{"the field inside another object", `{"config":{"packageManager":"pnpm@` + PnpmVersion + `"}}`, "packageManager"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := VerifyPackageManager([]byte(tt.file))
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && err == nil:
				t.Fatal("the file was accepted")
			case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
				t.Errorf("error %q does not mention %q", err, tt.wantErr)
			case tt.wantErr != "" && !strings.Contains(err.Error(), "pnpm@"+PnpmVersion):
				t.Errorf("error %q does not name the version to use", err)
			}
		})
	}
}

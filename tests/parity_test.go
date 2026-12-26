package conformance

import "testing"

// parityInputs are actions outside the case tables. The Go binary must give
// the same verdict as the bash hooks for each of them, except where goStricter
// marks a deliberate difference: the binary denies what the scripts let
// through. The binary must never allow what the scripts deny.
var parityInputs = []struct {
	check      string
	input      string
	goStricter bool
}{
	// use-effect
	{check: "block-use-effect", input: `{"tool_input":{"file_path":"src/a.ts","content":"useLayoutEffect(() => {})"}}`},
	{check: "block-use-effect", input: `{"tool_input":{"path":"src\\App.tsx","content":"useEffect(() => {})"}}`},
	{check: "block-use-effect", input: `{"tool_input":{"path":".cursor/hooks.json","content":"{}"}}`},
	{check: "block-use-effect", input: `{"tool_input":{"path":"docs/eslint.config.md","content":"notes"}}`},
	{check: "block-use-effect", input: `{"tool_input":{"path":"README.md","content":"useEffect is forbidden"}}`},
	{check: "block-use-effect", input: `{"tool_input":{"path":"src/a.ts","content":"const myuseEffectx = 1"}}`},
	{check: "block-use-effect", input: `{"path":"app/page.jsx","new_string":"React.useEffect(() => {})"}`},
	{check: "block-use-effect", input: `{"tool_input":{"edits":[{"path":"src/A.tsx","new_string":"useEffect(() => {})"}]}}`, goStricter: true},
	{check: "block-use-effect", input: `{"tool_input":{"targetFile":"src/A.tsx","content":"useEffect(() => {})"}}`, goStricter: true},

	// pnpm-only
	{check: "block-npm", input: `{"tool_input":{"command":"npm.cmd install"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"/usr/bin/npx create-vite"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"echo $(npm root)"}}`},
	{check: "block-npm", input: "{\"tool_input\":{\"command\":\"echo `npm root`\"}}"},
	{check: "block-npm", input: `{"tool_input":{"command":"bash -c 'npm i'"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"eval \"npm i\""}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"sudo -E npm i"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"env A=1 npm i"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"command -v npm"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"pnpm install && pnpm dlx create-vite"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"git commit -m \"npm install\""}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"echo npm"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"ls # npm install"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"cat x > package-lock.json"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"sed -i s/a/b/ package-lock.json"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"sed s/a/b/ package-lock.json"}}`},
	{check: "block-npm", input: `{"tool_input":{"command":"rm package-lock.json"}}`},
	{check: "block-npm", input: `{"tool_input":{"path":"packages/web/package-lock.json","content":"{}"}}`},
	{check: "block-npm", input: `{"command":"npm ci","tool_input":{}}`},
	{check: "block-npm", input: `{"tool_input":{"files":["package-lock.json"]}}`, goStricter: true},
	// Nested deeper than the analyzer follows: the scripts give up and allow.
	{check: "block-npm", input: `{"tool_input":{"command":"echo $(echo $(echo $(echo $(echo $(echo $(echo $(echo $(echo $(npm install)))))))))"}}`, goStricter: true},
	// A tool_input that is not an object cannot be read.
	{check: "block-npm", input: `{"tool_input":["npm install"]}`, goStricter: true},

	// lint-config
	{check: "block-eslint-config-edit", input: `{"tool_input":{"path":"eslint.config.mjs","content":"export default []"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"file_path":"web/.eslintrc.json","content":"{}"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"path":"docs/eslint.config.md","content":"notes"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"edits":[{"path":"eslint.config.ts","new_string":"x"}]}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"rm eslint.config.js"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"cat eslint.config.js"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"echo x > .eslintrc"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"sed -i s/a/b/ eslint.config.js"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"sed -n p eslint.config.js"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"echo $(rm eslint.config.js)"}}`},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"sudo rm eslint.config.js"}}`, goStricter: true},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"env rm .eslintrc"}}`, goStricter: true},
	{check: "block-eslint-config-edit", input: `{"tool_input":{"command":"bash -c \"rm eslint.config.js\""}}`, goStricter: true},
	{check: "block-eslint-config-edit", input: "{\"tool_input\":{\"command\":\"echo `rm eslint.config.js`\"}}", goStricter: true},

	// shell-bypass
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"git commit --no-verify -m x"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"git push --no-verify"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"git config core.hooksPath /dev/null"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"rm -rf .githooks/"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"cp x .cursor/hooks.json"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"chmod -x .githooks/pre-commit"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"echo hi > src/a.ts"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"sed -i s/a/b/ src/a.ts"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"tee app/x.ts"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"cd C:\\repo && echo hi > src\\a.ts"}}`},
	{check: "block-shell-bypass", input: "{\"tool_input\":{\"command\":\"echo hi\u00a0>\u00a0src/a.ts\"}}"},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"ls src/ && cat src/a.ts"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"command":"git status"}}`},
	{check: "block-shell-bypass", input: `{"tool_input":{"path":"src/a.ts","content":"x"}}`},
}

func TestGoMatchesBashOutsideTheTables(t *testing.T) {
	verdictOf := func(t *testing.T, name string, c hookCase) string {
		t.Helper()
		for _, r := range runners {
			if r.name == name {
				got, err := r.verdict(c)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				return got
			}
		}
		t.Fatalf("no runner named %q", name)
		return ""
	}

	for _, in := range parityInputs {
		t.Run(in.check+"/"+in.input, func(t *testing.T) {
			t.Parallel()

			c := hookCase{Check: in.check, Raw: &in.input}
			bash, compiled := verdictOf(t, "bash", c), verdictOf(t, "go", c)

			switch {
			case in.goStricter && (bash != verdictAllow || compiled != verdictDeny):
				t.Errorf("bash %s, go %s; want bash allow and go deny (marked goStricter)", bash, compiled)
			case !in.goStricter && bash != compiled:
				t.Errorf("bash %s, go %s; want the same verdict", bash, compiled)
			}
		})
	}
}

package checks

import (
	"fmt"
	"regexp"
	"strings"
)

// Subagent is the subagent an agent is about to start, as its harness
// describes it.
type Subagent struct {
	Type  string // the kind of subagent, as the harness names it
	Model string // the model it would run on; empty when the harness says none
}

// profileModel is a model of the families of the xAI profile
// (profiles/models/xai.md), with the options the harness may add in brackets,
// as in grok-4.7[effort=high]. A subagent on any other model is billed as
// third-party usage, even when the agent that starts it runs on one of these.
//
// The name is matched whole: text after it, a second line or a character that
// is not of a model name makes it some other value, and that is denied.
var profileModel = regexp.MustCompile(`^(grok|composer)-[a-z0-9][a-z0-9.-]*(\[[a-z0-9=_,. -]*\])?$`)

// inheritedModel is what a subagent declares to run on the model of the agent
// that starts it.
const inheritedModel = "inherit"

// subagentModels denies a subagent whose model is not one of the profile.
//
// A subagent with no model named is denied too: nothing proves which model
// would run. Reading too much as a third-party model blocks a subagent that
// was fine, while reading too little lets one through that is charged.
var subagentModels = Rule{Subagent: func(sub *Subagent, _ Settings) Verdict {
	if sub == nil {
		return FailClosed("subagent-models", "la entrada no describe un subagente")
	}
	model := strings.ToLower(strings.TrimSpace(sub.Model))
	if model == inheritedModel || profileModel.MatchString(model) {
		return allow()
	}
	named := fmt.Sprintf("usaría el modelo %q", sub.Model)
	if model == "" {
		named = "no declara con qué modelo corre"
	}
	return deny(
		fmt.Sprintf("Bloqueado por agent-harness: el subagente %q %s. Solo se permiten modelos grok-* y composer-*.", sub.Type, named),
		"Check subagent-models: lanza el subagente con un modelo grok-* o composer-* del perfil, o con `model: inherit`. "+
			"Si este tipo de subagente solo funciona con un modelo de terceros, no lo uses: haz la tarea tú mismo o díselo al usuario. "+
			"No busques otra vía para lanzarlo.",
	)
}}

package run

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/staysup/agentbus/event"
	"github.com/staysup/agentbus/harness"
	"github.com/staysup/agentbus/store"
)

// The transcript a turn gets when it runs on another harness than the
// session's latest turn. That turn's history is in the other vendor's format,
// with tool calls, thinking and encrypted reasoning this harness cannot read,
// so the turn starts fresh and its prompt begins with the earlier turns as
// plain text: each message and the agent's final reply, oldest
// first, naming the agent. What the earlier agents did in files is in the
// folder, which a switched agent shares.
//
// It is not a translation: tool calls and their results are left out. Its
// budget keeps the prompt within MaxPrompt and the transcript within
// TranscriptMax; past it the oldest turns are left out, and it says how many.

// TranscriptMax bounds a transcript, in bytes.
const TranscriptMax = 48 << 10

// Each turn's prompt and reply are cut to these, in bytes.
const (
	transcriptPromptMax = 4 << 10
	transcriptReplyMax  = 8 << 10
	transcriptNotesMax  = 8 << 10
)

const (
	transcriptHead = "[AgentBus: this conversation started before you joined it. Earlier turns ran on other agents. " +
		"Below are the earlier messages, delivered corrections, and final replies, oldest first. " +
		"Tool calls are left out. Any files those agents changed are in your current folder.]\n\n"
	transcriptLostHead = "[AgentBus: the earlier turns of this conversation cannot be sent to you in full: " +
		"their history was not all stored, as when AgentBus stopped during a turn. " +
		"Below are the earlier messages, delivered corrections, and final replies, oldest first. " +
		"Tool calls are left out. Any files changed in those turns are in your current folder. " +
		"The newest of them may not have finished and may have changed files in part: check the folder before going on.]\n\n"
	// transcriptRanHead opens the earlier turns when some of them ran a
	// command line and no model: before the session's first agent turn, or
	// after the turn a vendor's resume would carry on from. It also opens
	// them when the vendor's resume cannot carry on (no resume_id, or the
	// session used own replay).
	transcriptRanHead = "[AgentBus: this conversation's earlier turns follow as text, oldest first: " +
		"the messages, delivered corrections, final replies, and each command line that ran in the folder, " +
		"with its exit code and output. Tool calls are left out. Any files changed are in your current folder.]\n\n"
	transcriptFoot = "[AgentBus: end of the earlier turns. The new message to you follows.]\n\n"
	// transcriptNoneFit stands for the earlier turns when none fits beside
	// the prompt, under a head that says the history is lost.
	transcriptNoneFit = "[No earlier turn fits beside the new message, so none is shown.]\n\n"
)

// transcript is the context for a turn of session that gets the earlier turns
// as text, for a prompt of promptLen bytes, opening with head. It is "" when
// the session has no earlier turn with words in it.
func (e *Engine) transcript(session string, promptLen int, head string) (string, error) {
	turns, err := e.cfg.History.Transcript(session)
	if err != nil {
		return "", err
	}
	budget := TranscriptMax
	if room := MaxPrompt - promptLen; room < budget {
		budget = room
	}
	budget -= len(head) + len(transcriptFoot) + 64 // the note on turns left out
	messages := make([]string, len(turns))
	total := 0
	for i, t := range turns {
		messages[i] = transcriptNotes(t.Delivered, t.DeliveredCut)
		if hasWords(t) || messages[i] != "" {
			total++
		}
	}
	// The newest turns first, so the budget keeps them; then oldest first.
	var parts []string
	used := 0
	for i := len(turns) - 1; i >= 0; i-- {
		t := turns[i]
		if !hasWords(t) && messages[i] == "" {
			continue
		}
		part := ""
		if t.Ran.NoModel {
			// A turn that ran no model: what it ran, as every history shows it.
			part = "--- Turn " + strconv.Itoa(i+1) + ", a command line ran ---\n" + store.RanText(t.Turn, t.Ran) + "\n"
		} else {
			part = transcriptTurn(i+1, e.agentLabel(t.AgentID, t.Agent, t.Model), t, messages[i])
		}
		if used+len(part) > budget {
			break
		}
		used += len(part)
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString(head)
	if left := total - len(parts); left > 0 {
		b.WriteString("[" + strconv.Itoa(left) + " earlier turns are left out: they do not fit.]\n\n")
	}
	for i := len(parts) - 1; i >= 0; i-- {
		b.WriteString(parts[i])
	}
	b.WriteString(transcriptFoot)
	return b.String(), nil
}

// hasWords: the turn has words to show. A turn that ran no model has them
// when it has something to add (store.RanText).
func hasWords(t store.TranscriptTurn) bool {
	if t.Ran.NoModel {
		return store.RanText(t.Turn, t.Ran) != ""
	}
	return strings.TrimSpace(t.Prompt) != "" || strings.TrimSpace(t.Reply) != ""
}

// transcriptNotes keeps delivered messages in the order the model saw them.
func transcriptNotes(notes []string, cut bool) string {
	var b strings.Builder
	const omitted = "[Some delivered messages are left out: they do not fit.]\n\n"
	for _, text := range notes {
		const heading = "Delivered while this turn was working:\n"
		room := transcriptNotesMax - b.Len() - len(heading) - len(omitted) - 2
		if len(text) > room {
			cut = true
			break
		}
		b.WriteString(heading + text + "\n\n")
	}
	if cut {
		b.WriteString(omitted)
	}
	return b.String()
}

// transcriptTurn is one turn of a transcript.
func transcriptTurn(n int, agent string, t store.TranscriptTurn, notes string) string {
	var b strings.Builder
	num := strconv.Itoa(n)
	sender := "the person"
	switch t.Origin.Kind {
	case event.OriginAsked:
		sender = "an agent"
		if t.Origin.Turn != "" || t.Origin.Session != "" {
			sender += " (session " + t.Origin.Session + ", turn " + t.Origin.Turn + ")"
		}
	case event.OriginResult, event.OriginRetry:
		sender = "AgentBus"
	}
	b.WriteString("--- Turn " + num + ", " + sender + " to " + agent + " ---\n")
	b.WriteString(cutTo(strings.TrimSpace(t.Prompt), transcriptPromptMax, t.PromptCut))
	b.WriteString("\n\n" + notes + "--- Turn " + num + ", " + agent + " replied ---\n")
	if r := strings.TrimSpace(t.Reply); r != "" {
		b.WriteString(cutTo(r, transcriptReplyMax, t.ReplyCut))
	} else {
		b.WriteString("(no reply: the turn ended without one)")
	}
	b.WriteString("\n\n")
	return b.String()
}

// cutTo is s cut to max bytes on a rune boundary, marked when anything was
// cut, here or before (cut).
func cutTo(s string, max int, cut bool) string {
	if len(s) > max {
		n := max
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s, cut = s[:n], true
	}
	if cut {
		s += " [… cut]"
	}
	return s
}

// agentLabel names an earlier turn's agent: the saved agent's name, else its
// harness, with the model its last call asked for.
func (e *Engine) agentLabel(id, harnessName, model string) string {
	name := ""
	if id != "" && e.cfg.AgentName != nil {
		name = e.cfg.AgentName(id)
	}
	if name == "" {
		name = harnessName
		if h, ok := harness.Get(harnessName); ok {
			name = h.Info().Label
		}
	}
	if name == "" {
		name = "an agent"
	}
	if model != "" {
		name += " (model " + model + ")"
	}
	return name
}

// lostHead is transcriptLostHead naming the turn whose history is missing
// and why, as its record's history.missing does: a turn never runs on a
// shorter history without saying which part it lacks.
func lostHead(turn, why string) string {
	if turn == "" {
		return transcriptLostHead
	}
	return strings.TrimSuffix(transcriptLostHead, "]\n\n") + " The history missing is turn " + turn + "'s: " + strings.TrimSuffix(why, ".") + ".]\n\n"
}

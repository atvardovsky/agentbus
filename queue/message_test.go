package queue

import (
	"strings"
	"testing"

	"github.com/staysup/agentbus/ids"
)

// Every turn job gets its message's id from control when it is made, never
// from the caller: a key retry answers the same id, and a caller that sends
// one has it replaced.
func TestEveryTurnHasItsOwnMessageID(t *testing.T) {
	q, _ := open(t)
	a, err := askTurn(q, asked("p", "t_1", "p", 1), "k1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := askTurn(q, asked("p", "t_1", "p", 1), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(a.Links.Message), "m_") || len(a.Links.Message) != 18 || a.Links.Message == b.Links.Message {
		t.Fatalf("messages %q and %q, want two distinct m_ ids", a.Links.Message, b.Links.Message)
	}
	again, err := askTurn(q, asked("p", "t_1", "p", 1), "k1")
	if err != nil || again.ID != a.ID || again.Links.Message != a.Links.Message {
		t.Fatalf("a key retry: %s %q %v, want %s %q", again.ID, again.Links.Message, err, a.ID, a.Links.Message)
	}
	// The id is not part of what was asked: a caller's own id is ignored by
	// the key check, and a new job's id is control's.
	l := asked("p", "t_1", "p", 1)
	l.Message = "m_callermade"
	if again, err := askTurn(q, l, "k1"); err != nil || again.ID != a.ID || again.Links.Message != a.Links.Message {
		t.Fatalf("a key retry naming its own message: %s %q %v", again.ID, again.Links.Message, err)
	}
	if c, err := askTurn(q, l, ""); err != nil || c.Links.Message == "m_callermade" || c.Links.Message == "" {
		t.Fatalf("a new job naming its own message: %q %v", c.Links.Message, err)
	}
}

// What a turn answers is fixed when its job is made: a caller's message
// answers itself, a delivered result the session's target then, and a turn
// made later never changes an earlier one's (CodeRabbit, two rounds on the
// earlier scan of the session's rows).
func TestAnsweringIsFixedWhenMade(t *testing.T) {
	q, _ := open(t)
	ask, err := askTurn(q, asked("p", "t_1", "p", 1), "")
	if err != nil {
		t.Fatal(err)
	}
	s := ask.Session
	in := func(l Links) Job {
		t.Helper()
		j, _, err := q.CreateTurnLinked(DefaultTeam, "", Spec{Harness: "claude", Session: ids.SessionID(s), Folder: "/x", Isolate: true, Prompt: "hi"}, l, testLimits, nil)
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	result := func() Links {
		return Links{ResultOf: &ResultOf{Job: "job_r", Kind: KindTurn, Session: "s_review", Turn: "t_review"}}
	}
	// The thread hears its reviewer: a result delivered into it.
	heard := in(result())
	if heard.Links.Message == "" || heard.Links.Message == ask.Links.Message {
		t.Fatalf("the result's own message %q", heard.Links.Message)
	}
	if ask.Answering() != ask.Links.Message || heard.Answering() != ask.Links.Message {
		t.Fatalf("the ask answers %q, the result %q; want both the ask %q", ask.Answering(), heard.Answering(), ask.Links.Message)
	}
	// A follow-up ask, then a result after it: the result answers the
	// follow-up, and the earlier turns still answer the first ask.
	next := in(asked("p", "t_2", "p", 1))
	after := in(result())
	if next.Answering() != next.Links.Message || after.Answering() != next.Links.Message {
		t.Fatalf("the follow-up answers %q, the result after it %q; want %q", next.Answering(), after.Answering(), next.Links.Message)
	}
	for _, j := range []Job{ask, heard} {
		again, err := q.Get(DefaultTeam, j.ID)
		if err != nil || again.Answering() != ask.Links.Message {
			t.Fatalf("%s answers %q after the follow-up (%v), want %q", j.ID, again.Answering(), err, ask.Links.Message)
		}
	}
	// A result in a session with no turn answers nothing; so does a command.
	if (Job{Kind: KindExec}).Answering() != "" {
		t.Fatal("a command answers a message")
	}
	// A caller's answers is control's, never sent.
	l := asked("p", "t_3", "p", 1)
	l.Answers = "m_callermade"
	if c, err := askTurn(q, l, ""); err != nil || c.Answering() != c.Links.Message {
		t.Fatalf("a caller-sent answers: %q %v", c.Answering(), err)
	}
}

// A delivered result names the ask it answers, and has a message of its own.
func TestDeliveryRepliesToTheAsk(t *testing.T) {
	q, _ := open(t)
	r := runner(t, q, 5)
	parent := job(t, q, "")
	_, pa := take(t, q, r)
	if _, _, err := q.Start(r.ID, pa.ID, pa.Number, lease); err != nil {
		t.Fatal(err)
	}
	links := asked(parent.Session, parent.Turn, parent.Session, 1)
	var children []Job
	for _, prompt := range []string{"Check A", "Check B"} {
		spec := Spec{Harness: "claude", AgentID: "ag_worker", Folder: "/x", Isolate: true, Prompt: prompt}
		child, _, err := q.CreateTurnLinked(DefaultTeam, "", spec, links, testLimits, nil)
		if err != nil {
			t.Fatal(err)
		}
		children = append(children, child)
	}
	if children[0].Session == children[1].Session {
		t.Fatal("the asks should get separate sessions")
	}
	for _, i := range []int{1, 0} {
		child := children[i]
		did, why, err := q.deliverResult(DefaultTeam, "on_1", parent.Session, Maker{Session: parent.Session, Turn: parent.Turn}, child, nil, nil, nil, nil, nil)
		if err != nil || why != "" || did == "" {
			t.Fatalf("deliver: %q %q %v", did, why, err)
		}
		d, err := q.Get(DefaultTeam, did)
		if err != nil {
			t.Fatal(err)
		}
		if d.Links.ResultOf == nil || d.Links.ResultOf.ReplyTo != child.Links.Message || child.Links.Message == "" {
			t.Fatalf("the delivery replies to %+v, want the ask %q", d.Links.ResultOf, child.Links.Message)
		}
		line := "Session: " + child.Session + "\nIn reply to request: " + string(child.Links.Message) + "\n"
		if strings.Count(d.Spec.Prompt, "\nIn reply to request: ") != 1 || !strings.Contains(d.Spec.Prompt, line) || strings.Contains(d.Spec.Prompt, string(children[1-i].Links.Message)) {
			t.Fatalf("the delivery should name only ask %q after its session: %s", child.Links.Message, d.Spec.Prompt)
		}
		if d.Links.Message == "" || d.Links.Message == child.Links.Message || d.Links.Message == parent.Links.Message {
			t.Fatalf("the delivery's own message %q", d.Links.Message)
		}
	}
	if strings.Contains(ResultPrompt(Job{Kind: KindTurn}, nil, "old reply", nil), "In reply to request:") {
		t.Fatal("a result with no request ID should have no correlation line")
	}
}

func TestResultCorrelationPreservesSteeringLimit(t *testing.T) {
	q, _ := open(t)
	a, _, _ := running(t, q)
	const ask = ids.MessageID("m_0000000000000001")
	text := "Session: child\n"
	text += resultReplyHeader(ask) + strings.Repeat("x", MaxNote-len(text))
	links := Links{ResultOf: &ResultOf{Kind: KindTurn, ReplyTo: ask}}
	result := message(t, q, a.Session, steerSpec("", text), links)
	if result.Links.Steer != SteerOffered {
		t.Fatalf("result at the steering limit: %q, want %q", result.Links.Steer, SteerOffered)
	}
	if ordinary := message(t, q, a.Session, steerSpec("", text), Links{}); ordinary.Links.Steer != SteerTooLong {
		t.Fatalf("ordinary message above the limit: %q, want %q", ordinary.Links.Steer, SteerTooLong)
	}
}

func TestResultCorrelationLeavesCommandPromptsUnchanged(t *testing.T) {
	const ask = ids.MessageID("m_0000000000000001")
	for _, job := range []Job{
		{Kind: KindExec, Spec: Spec{Command: "echo ready"}},
		{Kind: KindTurn, Spec: Spec{Harness: "shell", Prompt: "echo ready"}},
	} {
		want := ResultPrompt(job, nil, "", nil)
		job.Links.Answers = ask
		if got := ResultPrompt(job, nil, "", nil); got != want || strings.Contains(got, "In reply to request:") {
			t.Errorf("%s (%s) command prompt changed when a reply ID was present:\n%s", job.Kind, job.Spec.Harness, got)
		}
	}
}

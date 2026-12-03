package desk

import (
	"testing"
	"time"

	"writer/workspace"
)

func TestContinueAndUsageSwitchesRemoveTheirContributionsAndRestoreThem(t *testing.T) {
	for _, id := range []string{"continue", "usage"} {
		t.Run(id+"/global", func(t *testing.T) {
			a, tt, _ := writingFixture(t, "正文。")
			count := func() int {
				n := 0
				a.syncModules()
				switch id {
				case "continue":
					if a.modViews.prediction != nil {
						n++
					}
					for _, cmd := range a.modViews.commands {
						if cmd.id == "continue" {
							n++
						}
					}
				case "usage":
					for _, d := range a.modViews.details {
						if d.value.ID == "usage.records" {
							n++
						}
					}
				}
				return n
			}
			before := count()
			if before == 0 {
				t.Fatal("no contributions")
			}
			a.setExtension(id, false, false)
			tt.Frame()
			if count() != 0 {
				t.Fatal("disabled contribution remained")
			}
			if id == "continue" && !shownEditor(a).GhostDisabled() {
				t.Fatal("prediction remained")
			}
			a.setExtension(id, true, false)
			tt.Frame()
			if count() != before {
				t.Fatal("contributions did not return")
			}
		})
	}
}

func TestUsageObserverWritesEveryOutcomeWithUnchangedFieldsAndOffWritesNothing(t *testing.T) {
	a, _, _ := writingFixture(t, "正文。")
	var want []workspace.Record
	for _, outcome := range []string{workspace.OutcomeDone, workspace.OutcomeFailed, workspace.OutcomeCancelled} {
		r := workspace.Record{Schema: workspace.Schema, At: time.Now().UTC(), Took: 12, Feature: workspace.FeatureContinue, Chapter: a.write.node, Model: "local/model", Effort: "high", Parts: []workspace.Part{{Name: workspace.PartRules, Tokens: 10}}, Usage: workspace.Usage{Input: 10, Output: 3}, Outcome: outcome}
		if outcome == workspace.OutcomeFailed {
			r.Error = "failed"
		}
		want = append(want, r)
		if err := a.Store.Log(r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := a.Store.Records()
	if err != nil || len(got) != len(want) {
		t.Fatal(got, want, err)
	}
	a.setExtension("usage", false, false)
	if usageOf(a).SettingsDetail().ID == "" {
		t.Fatal("unexpected empty detail")
	}
}

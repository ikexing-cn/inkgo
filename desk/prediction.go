package desk

import (
	"context"
	"sync/atomic"

	"writer/editor"
	"writer/modules"
)

type predictionFeed struct {
	value    atomic.Pointer[modules.PredictionProvider]
	revision uint64
}

type chapterPrediction struct {
	feed    *predictionFeed
	chapter string
}

func (p chapterPrediction) Suggest(ctx context.Context, before string) (string, error) {
	if v := p.feed.value.Load(); v != nil && v.Predictor != nil {
		return v.Predictor(p.chapter).Suggest(ctx, before)
	}
	return "", nil
}

func (a *App) feedPrediction() {
	a.syncModules()
	revision := a.modViews.version
	if revision != a.prediction.revision {
		a.prediction.revision = revision
		a.prediction.value.Store(a.modViews.prediction)
	}
	value := a.prediction.value.Load()
	for _, chapter := range a.write.open {
		ed := chapter.ed
		if ed == nil {
			continue
		}
		if ed.GhostDisabled() != (value == nil) {
			ed.SetGhostDisabled(value == nil)
		}
		if value != nil && value.OnDemand != nil {
			ed.SetGhostOnDemand(value.OnDemand())
		}
	}
}

func (a *App) predictionNote() string {
	if v := a.prediction.value.Load(); v != nil && v.Note != nil {
		return v.Note()
	}
	return ""
}

var _ editor.GhostProvider = chapterPrediction{}
